package main

import (
	"net/http"
	"strconv"

	conflictv1 "github.com/koz/filevault/gen/conflict/v1"
)

func (g *gateway) handleLock(w http.ResponseWriter, r *http.Request) {
	fileID := r.PathValue("id")
	resp, err := g.conflict.LockFile(r.Context(), &conflictv1.LockFileRequest{FileId: fileID, UserId: userID(r)})
	if err != nil {
		writeError(w, err)
		return
	}
	if resp.GetLocked() {
		g.logAudit(r.Context(), userID(r), "file.lock", "file", fileID, "{}")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"locked": resp.GetLocked(), "locked_by": resp.GetLockedBy(), "locked_at": resp.GetLockedAt(),
	})
}

func (g *gateway) handleUnlock(w http.ResponseWriter, r *http.Request) {
	fileID := r.PathValue("id")
	_, err := g.conflict.UnlockFile(r.Context(), &conflictv1.UnlockFileRequest{FileId: fileID, UserId: userID(r)})
	if err != nil {
		writeError(w, err)
		return
	}
	g.logAudit(r.Context(), userID(r), "file.unlock", "file", fileID, "{}")
	writeJSON(w, http.StatusOK, map[string]any{"locked": false})
}

func (g *gateway) handleCheckConflict(w http.ResponseWriter, r *http.Request) {
	base, _ := strconv.Atoi(r.URL.Query().Get("base"))
	resp, err := g.conflict.CheckConflict(r.Context(), &conflictv1.CheckConflictRequest{
		FileId: r.PathValue("id"), BaseVersion: int32(base), UserId: userID(r),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"conflict":       resp.GetConflict(),
		"latest_version": resp.GetLatestVersion(),
		"locked_by":      resp.GetLockedBy(),
		"reason":         resp.GetReason(),
	})
}

func (g *gateway) handleResolveConflict(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Strategy string `json:"strategy"`
	}
	_ = decodeJSON(r, &body)
	fileID := r.PathValue("id")
	resp, err := g.conflict.ResolveConflict(r.Context(), &conflictv1.ResolveConflictRequest{
		FileId: fileID, UserId: userID(r), Strategy: body.Strategy,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	g.logAudit(r.Context(), userID(r), "file.resolve_conflict", "file", fileID, `{"strategy":"`+body.Strategy+`"}`)
	writeJSON(w, http.StatusOK, map[string]any{
		"resolved": resp.GetResolved(), "latest_version": resp.GetLatestVersion(),
	})
}
