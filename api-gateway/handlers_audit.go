package main

import (
	"net/http"
	"strconv"

	auditv1 "github.com/koz/filevault/gen/audit/v1"
)

func (g *gateway) handleAuditLog(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	resp, err := g.audit.GetAuditLog(r.Context(), &auditv1.GetAuditLogRequest{
		ResourceType: r.URL.Query().Get("resource_type"),
		ResourceId:   r.URL.Query().Get("resource_id"),
		Action:       r.URL.Query().Get("action"),
		Limit:        int32(limit),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": auditJSON(resp.GetEntries())})
}

func (g *gateway) handleMyActivity(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	resp, err := g.audit.GetUserActivity(r.Context(), &auditv1.GetUserActivityRequest{
		UserId: userID(r), Limit: int32(limit),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": auditJSON(resp.GetEntries())})
}

func auditJSON(entries []*auditv1.AuditEntry) []map[string]any {
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		out = append(out, map[string]any{
			"id": e.GetId(), "user_id": e.GetUserId(), "user_name": e.GetUserName(),
			"action": e.GetAction(), "resource_type": e.GetResourceType(),
			"resource_id": e.GetResourceId(), "metadata": e.GetMetadata(),
			"created_at": e.GetCreatedAt(),
		})
	}
	return out
}
