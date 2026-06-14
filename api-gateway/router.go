package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/koz/filevault/internal/config"
)

// routes builds the full HTTP router: JSON API under /api and the static
// frontend everywhere else.
func (g *gateway) routes() http.Handler {
	mux := http.NewServeMux()
	auth := g.requireAuth

	// Health check.
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Auth (public).
	mux.HandleFunc("POST /api/auth/register", g.handleRegister)
	mux.HandleFunc("POST /api/auth/login", g.handleLogin)
	mux.HandleFunc("GET /api/auth/me", auth(g.handleMe))

	// Dashboard.
	mux.HandleFunc("GET /api/stats", auth(g.handleStats))

	// Files.
	mux.HandleFunc("GET /api/files", auth(g.handleListFiles))
	mux.HandleFunc("POST /api/files", auth(g.handleUploadFile))
	mux.HandleFunc("GET /api/files/{id}", auth(g.handleGetFile))
	mux.HandleFunc("DELETE /api/files/{id}", auth(g.handleDeleteFile))
	mux.HandleFunc("GET /api/files/{id}/download", auth(g.handleDownloadFile))

	// Versions.
	mux.HandleFunc("GET /api/files/{id}/versions", auth(g.handleFileHistory))
	mux.HandleFunc("POST /api/files/{id}/revert", auth(g.handleRevert))
	mux.HandleFunc("GET /api/files/{id}/compare", auth(g.handleCompare))

	// Conflicts / locks.
	mux.HandleFunc("POST /api/files/{id}/lock", auth(g.handleLock))
	mux.HandleFunc("POST /api/files/{id}/unlock", auth(g.handleUnlock))
	mux.HandleFunc("GET /api/files/{id}/conflict", auth(g.handleCheckConflict))
	mux.HandleFunc("POST /api/files/{id}/resolve", auth(g.handleResolveConflict))

	// Teams.
	mux.HandleFunc("GET /api/teams", auth(g.handleListTeams))
	mux.HandleFunc("POST /api/teams", auth(g.handleCreateTeam))
	mux.HandleFunc("GET /api/teams/{id}/members", auth(g.handleListMembers))
	mux.HandleFunc("POST /api/teams/{id}/members", auth(g.handleAddMember))
	mux.HandleFunc("PATCH /api/teams/{id}/members/{userId}", auth(g.handleSetRole))
	mux.HandleFunc("DELETE /api/teams/{id}/members/{userId}", auth(g.handleRemoveMember))
	mux.HandleFunc("GET /api/teams/{id}/files", auth(g.handleTeamFiles))

	// Audit.
	mux.HandleFunc("GET /api/audit", auth(g.handleAuditLog))
	mux.HandleFunc("GET /api/audit/me", auth(g.handleMyActivity))

	// Static frontend (everything not under /api).
	mux.Handle("/", g.staticHandler())
	return mux
}

// staticHandler serves the frontend directory, falling back to index.html so
// the single-page app handles its own routing.
func (g *gateway) staticHandler() http.Handler {
	dir := config.Get("FRONTEND_DIR", "./frontend")
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeMessage(w, http.StatusNotFound, "not found")
			return
		}
		clean := filepath.Clean(r.URL.Path)
		if clean != "/" {
			if _, err := os.Stat(filepath.Join(dir, clean)); os.IsNotExist(err) {
				http.ServeFile(w, r, filepath.Join(dir, "index.html"))
				return
			}
		}
		fs.ServeHTTP(w, r)
	})
}
