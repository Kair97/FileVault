package main

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	teamv1 "github.com/koz/filevault/gen/team/v1"
)

var validRoles = map[string]bool{"viewer": true, "editor": true, "admin": true}

// Server implements teamv1.TeamServiceServer.
type Server struct {
	teamv1.UnimplementedTeamServiceServer
	db *pgxpool.Pool
}

// NewServer builds the team gRPC service.
func NewServer(db *pgxpool.Pool) *Server { return &Server{db: db} }

// CreateTeam creates a team and enrolls the owner as an admin member.
func (s *Server) CreateTeam(ctx context.Context, req *teamv1.CreateTeamRequest) (*teamv1.Team, error) {
	name := strings.TrimSpace(req.GetName())
	if name == "" {
		return nil, status.Error(codes.InvalidArgument, "team name is required")
	}
	if req.GetOwnerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "owner_id is required")
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "begin: %v", err)
	}
	defer tx.Rollback(ctx)

	var id, createdAt string
	if err := tx.QueryRow(ctx,
		`INSERT INTO teams (name, owner_id) VALUES ($1,$2) RETURNING id, created_at::text`,
		name, req.GetOwnerId()).Scan(&id, &createdAt); err != nil {
		return nil, status.Errorf(codes.Internal, "create team: %v", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO team_members (team_id, user_id, role) VALUES ($1,$2,'admin')`,
		id, req.GetOwnerId()); err != nil {
		return nil, status.Errorf(codes.Internal, "enroll owner: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, status.Errorf(codes.Internal, "commit: %v", err)
	}
	return &teamv1.Team{Id: id, Name: name, OwnerId: req.GetOwnerId(), MemberCount: 1, CreatedAt: createdAt}, nil
}

// AddMember invites a user (by email) into a team with a role.
func (s *Server) AddMember(ctx context.Context, req *teamv1.AddMemberRequest) (*teamv1.Member, error) {
	role := strings.ToLower(req.GetRole())
	if role == "" {
		role = "viewer"
	}
	if !validRoles[role] {
		return nil, status.Error(codes.InvalidArgument, "role must be viewer, editor or admin")
	}
	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))

	var userID, name string
	err := s.db.QueryRow(ctx, `SELECT id, name FROM users WHERE email = $1`, email).Scan(&userID, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "no user with that email")
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "lookup user: %v", err)
	}

	var addedAt string
	err = s.db.QueryRow(ctx,
		`INSERT INTO team_members (team_id, user_id, role) VALUES ($1,$2,$3)
		 ON CONFLICT (team_id, user_id) DO UPDATE SET role = EXCLUDED.role
		 RETURNING added_at::text`,
		req.GetTeamId(), userID, role).Scan(&addedAt)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "add member: %v", err)
	}
	return &teamv1.Member{
		TeamId: req.GetTeamId(), UserId: userID, Email: email,
		Name: name, Role: role, AddedAt: addedAt,
	}, nil
}

// RemoveMember removes a user from a team (the owner cannot be removed).
func (s *Server) RemoveMember(ctx context.Context, req *teamv1.RemoveMemberRequest) (*teamv1.RemoveMemberResponse, error) {
	var ownerID string
	if err := s.db.QueryRow(ctx, `SELECT owner_id FROM teams WHERE id = $1`, req.GetTeamId()).Scan(&ownerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, status.Error(codes.NotFound, "team not found")
		}
		return nil, status.Errorf(codes.Internal, "lookup team: %v", err)
	}
	if ownerID == req.GetUserId() {
		return nil, status.Error(codes.FailedPrecondition, "cannot remove the team owner")
	}
	tag, err := s.db.Exec(ctx,
		`DELETE FROM team_members WHERE team_id = $1 AND user_id = $2`,
		req.GetTeamId(), req.GetUserId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "remove member: %v", err)
	}
	return &teamv1.RemoveMemberResponse{Removed: tag.RowsAffected() > 0}, nil
}

// SetRole updates a member's role.
func (s *Server) SetRole(ctx context.Context, req *teamv1.SetRoleRequest) (*teamv1.Member, error) {
	role := strings.ToLower(req.GetRole())
	if !validRoles[role] {
		return nil, status.Error(codes.InvalidArgument, "role must be viewer, editor or admin")
	}
	var email, name, addedAt string
	err := s.db.QueryRow(ctx,
		`UPDATE team_members tm SET role = $3
		 FROM users u WHERE tm.user_id = u.id AND tm.team_id = $1 AND tm.user_id = $2
		 RETURNING u.email, u.name, tm.added_at::text`,
		req.GetTeamId(), req.GetUserId(), role).Scan(&email, &name, &addedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "member not found")
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "set role: %v", err)
	}
	return &teamv1.Member{
		TeamId: req.GetTeamId(), UserId: req.GetUserId(), Email: email,
		Name: name, Role: role, AddedAt: addedAt,
	}, nil
}

// ListTeams returns teams the user belongs to.
func (s *Server) ListTeams(ctx context.Context, req *teamv1.ListTeamsRequest) (*teamv1.ListTeamsResponse, error) {
	rows, err := s.db.Query(ctx,
		`SELECT t.id, t.name, t.owner_id, t.created_at::text,
		        (SELECT COUNT(*) FROM team_members m WHERE m.team_id = t.id)
		 FROM teams t
		 JOIN team_members tm ON tm.team_id = t.id
		 WHERE tm.user_id = $1
		 ORDER BY t.created_at DESC`, req.GetUserId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list teams: %v", err)
	}
	defer rows.Close()

	var out []*teamv1.Team
	for rows.Next() {
		var t teamv1.Team
		if err := rows.Scan(&t.Id, &t.Name, &t.OwnerId, &t.CreatedAt, &t.MemberCount); err != nil {
			return nil, status.Errorf(codes.Internal, "scan team: %v", err)
		}
		out = append(out, &t)
	}
	return &teamv1.ListTeamsResponse{Teams: out}, nil
}

// ListMembers returns every member of a team with their role.
func (s *Server) ListMembers(ctx context.Context, req *teamv1.ListMembersRequest) (*teamv1.ListMembersResponse, error) {
	rows, err := s.db.Query(ctx,
		`SELECT tm.user_id, u.email, u.name, tm.role::text, tm.added_at::text
		 FROM team_members tm JOIN users u ON u.id = tm.user_id
		 WHERE tm.team_id = $1
		 ORDER BY tm.added_at ASC`, req.GetTeamId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list members: %v", err)
	}
	defer rows.Close()

	var out []*teamv1.Member
	for rows.Next() {
		m := teamv1.Member{TeamId: req.GetTeamId()}
		if err := rows.Scan(&m.UserId, &m.Email, &m.Name, &m.Role, &m.AddedAt); err != nil {
			return nil, status.Errorf(codes.Internal, "scan member: %v", err)
		}
		out = append(out, &m)
	}
	return &teamv1.ListMembersResponse{Members: out}, nil
}

// ListTeamFiles returns files that belong to a team.
func (s *Server) ListTeamFiles(ctx context.Context, req *teamv1.ListTeamFilesRequest) (*teamv1.ListTeamFilesResponse, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id, name, size, mime_type, updated_at::text
		 FROM files WHERE team_id = $1 ORDER BY updated_at DESC`, req.GetTeamId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "team files: %v", err)
	}
	defer rows.Close()

	var out []*teamv1.TeamFile
	for rows.Next() {
		var f teamv1.TeamFile
		if err := rows.Scan(&f.Id, &f.Name, &f.Size, &f.MimeType, &f.UpdatedAt); err != nil {
			return nil, status.Errorf(codes.Internal, "scan team file: %v", err)
		}
		out = append(out, &f)
	}
	return &teamv1.ListTeamFilesResponse{Files: out}, nil
}
