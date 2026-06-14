package main

import (
	"net/http"

	teamv1 "github.com/koz/filevault/gen/team/v1"
)

func teamsListReq(uid string) *teamv1.ListTeamsRequest {
	return &teamv1.ListTeamsRequest{UserId: uid}
}

func (g *gateway) handleListTeams(w http.ResponseWriter, r *http.Request) {
	resp, err := g.teams.ListTeams(r.Context(), teamsListReq(userID(r)))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(resp.GetTeams()))
	for _, t := range resp.GetTeams() {
		out = append(out, map[string]any{
			"id": t.GetId(), "name": t.GetName(), "owner_id": t.GetOwnerId(),
			"member_count": t.GetMemberCount(), "created_at": t.GetCreatedAt(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"teams": out})
}

func (g *gateway) handleCreateTeam(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeMessage(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	team, err := g.teams.CreateTeam(r.Context(), &teamv1.CreateTeamRequest{Name: body.Name, OwnerId: userID(r)})
	if err != nil {
		writeError(w, err)
		return
	}
	g.logAudit(r.Context(), userID(r), "team.create", "team", team.GetId(), "{}")
	writeJSON(w, http.StatusCreated, map[string]any{"team": map[string]any{
		"id": team.GetId(), "name": team.GetName(), "owner_id": team.GetOwnerId(),
		"member_count": team.GetMemberCount(), "created_at": team.GetCreatedAt(),
	}})
}

func (g *gateway) handleListMembers(w http.ResponseWriter, r *http.Request) {
	resp, err := g.teams.ListMembers(r.Context(), &teamv1.ListMembersRequest{TeamId: r.PathValue("id")})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": membersJSON(resp.GetMembers())})
}

func (g *gateway) handleAddMember(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeMessage(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	teamID := r.PathValue("id")
	m, err := g.teams.AddMember(r.Context(), &teamv1.AddMemberRequest{
		TeamId: teamID, Email: body.Email, Role: body.Role,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	g.logAudit(r.Context(), userID(r), "team.add_member", "team", teamID, `{"member":"`+m.GetEmail()+`"}`)
	writeJSON(w, http.StatusCreated, map[string]any{"member": memberJSON(m)})
}

func (g *gateway) handleSetRole(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeMessage(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	teamID := r.PathValue("id")
	m, err := g.teams.SetRole(r.Context(), &teamv1.SetRoleRequest{
		TeamId: teamID, UserId: r.PathValue("userId"), Role: body.Role,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	g.logAudit(r.Context(), userID(r), "team.set_role", "team", teamID, `{"role":"`+m.GetRole()+`"}`)
	writeJSON(w, http.StatusOK, map[string]any{"member": memberJSON(m)})
}

func (g *gateway) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	teamID := r.PathValue("id")
	_, err := g.teams.RemoveMember(r.Context(), &teamv1.RemoveMemberRequest{
		TeamId: teamID, UserId: r.PathValue("userId"),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	g.logAudit(r.Context(), userID(r), "team.remove_member", "team", teamID, "{}")
	writeJSON(w, http.StatusOK, map[string]any{"removed": true})
}

func (g *gateway) handleTeamFiles(w http.ResponseWriter, r *http.Request) {
	resp, err := g.teams.ListTeamFiles(r.Context(), &teamv1.ListTeamFilesRequest{TeamId: r.PathValue("id")})
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(resp.GetFiles()))
	for _, f := range resp.GetFiles() {
		out = append(out, map[string]any{
			"id": f.GetId(), "name": f.GetName(), "size": f.GetSize(),
			"mime_type": f.GetMimeType(), "updated_at": f.GetUpdatedAt(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": out})
}

func membersJSON(members []*teamv1.Member) []map[string]any {
	out := make([]map[string]any, 0, len(members))
	for _, m := range members {
		out = append(out, memberJSON(m))
	}
	return out
}

func memberJSON(m *teamv1.Member) map[string]any {
	return map[string]any{
		"team_id": m.GetTeamId(), "user_id": m.GetUserId(), "email": m.GetEmail(),
		"name": m.GetName(), "role": m.GetRole(), "added_at": m.GetAddedAt(),
	}
}
