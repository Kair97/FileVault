package main

import (
	"fmt"
	"io"
	"net/http"
	"strconv"

	filev1 "github.com/koz/filevault/gen/file/v1"
)

const maxUploadBytes = 64 << 20 // 64 MiB

func (g *gateway) handleListFiles(w http.ResponseWriter, r *http.Request) {
	resp, err := g.files.ListFiles(r.Context(), &filev1.ListFilesRequest{
		UserId: userID(r),
		TeamId: r.URL.Query().Get("team"),
		Query:  r.URL.Query().Get("q"),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(resp.GetFiles()))
	for _, f := range resp.GetFiles() {
		out = append(out, fileJSON(f))
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": out})
}

func (g *gateway) handleUploadFile(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeMessage(w, http.StatusBadRequest, "could not parse upload (max 64 MiB)")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeMessage(w, http.StatusBadRequest, "missing 'file' field")
		return
	}
	defer file.Close()

	content, err := io.ReadAll(io.LimitReader(file, maxUploadBytes))
	if err != nil {
		writeMessage(w, http.StatusBadRequest, "could not read uploaded file")
		return
	}

	name := r.FormValue("name")
	if name == "" {
		name = header.Filename
	}
	mime := header.Header.Get("Content-Type")

	resp, err := g.files.UploadFile(r.Context(), &filev1.UploadFileRequest{
		UserId:   userID(r),
		FileId:   r.FormValue("file_id"),
		Name:     name,
		TeamId:   r.FormValue("team_id"),
		MimeType: mime,
		Content:  content,
		Message:  r.FormValue("message"),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	meta := fmt.Sprintf(`{"version":%d,"deduplicated":%t,"size":%d}`,
		resp.GetVersionNumber(), resp.GetDeduplicated(), resp.GetFile().GetSize())
	g.logAudit(r.Context(), userID(r), "file.upload", "file", resp.GetFile().GetId(), meta)

	writeJSON(w, http.StatusCreated, map[string]any{
		"file":          fileJSON(resp.GetFile()),
		"version":       resp.GetVersionNumber(),
		"deduplicated":  resp.GetDeduplicated(),
	})
}

func (g *gateway) handleGetFile(w http.ResponseWriter, r *http.Request) {
	resp, err := g.files.GetFileMetadata(r.Context(), &filev1.GetFileMetadataRequest{FileId: r.PathValue("id")})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"file": fileJSON(resp)})
}

func (g *gateway) handleDeleteFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, err := g.files.DeleteFile(r.Context(), &filev1.DeleteFileRequest{FileId: id, UserId: userID(r)})
	if err != nil {
		writeError(w, err)
		return
	}
	g.logAudit(r.Context(), userID(r), "file.delete", "file", id, "{}")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (g *gateway) handleDownloadFile(w http.ResponseWriter, r *http.Request) {
	version, _ := strconv.Atoi(r.URL.Query().Get("version"))
	resp, err := g.files.DownloadFile(r.Context(), &filev1.DownloadFileRequest{
		FileId: r.PathValue("id"), VersionNumber: int32(version),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	mime := resp.GetMimeType()
	if mime == "" {
		mime = "application/octet-stream"
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", resp.GetName()))
	w.Header().Set("Content-Length", strconv.Itoa(len(resp.GetContent())))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(resp.GetContent())
}

// handleStats aggregates dashboard counters from the file and team services.
func (g *gateway) handleStats(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	files, err := g.files.ListFiles(r.Context(), &filev1.ListFilesRequest{UserId: uid})
	if err != nil {
		writeError(w, err)
		return
	}
	var totalVersions, totalStorage int64
	for _, f := range files.GetFiles() {
		totalVersions += int64(f.GetLatestVersion())
		totalStorage += f.GetSize()
	}

	var memberCount int32
	if teams, err := g.teams.ListTeams(r.Context(), teamsListReq(uid)); err == nil {
		for _, t := range teams.GetTeams() {
			memberCount += t.GetMemberCount()
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"total_files":   len(files.GetFiles()),
		"total_versions": totalVersions,
		"team_members":  memberCount,
		"storage_used":  totalStorage,
	})
}

func fileJSON(f *filev1.FileMetadata) map[string]any {
	return map[string]any{
		"id":             f.GetId(),
		"name":           f.GetName(),
		"owner_id":       f.GetOwnerId(),
		"team_id":        f.GetTeamId(),
		"sha256":         f.GetSha256Hash(),
		"size":           f.GetSize(),
		"mime_type":      f.GetMimeType(),
		"latest_version": f.GetLatestVersion(),
		"locked_by":      f.GetLockedBy(),
		"created_at":     f.GetCreatedAt(),
		"updated_at":     f.GetUpdatedAt(),
	}
}
