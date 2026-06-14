package main

import (
	"net/http"
	"strconv"

	versionv1 "github.com/koz/filevault/gen/version/v1"
)

func (g *gateway) handleFileHistory(w http.ResponseWriter, r *http.Request) {
	resp, err := g.versions.GetFileHistory(r.Context(), &versionv1.GetFileHistoryRequest{FileId: r.PathValue("id")})
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(resp.GetVersions()))
	for _, v := range resp.GetVersions() {
		out = append(out, versionJSON(v))
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": out})
}

func (g *gateway) handleRevert(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version int32 `json:"version"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeMessage(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	fileID := r.PathValue("id")
	resp, err := g.versions.RevertToVersion(r.Context(), &versionv1.RevertToVersionRequest{
		FileId: fileID, VersionNumber: body.Version, UserId: userID(r),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	g.logAudit(r.Context(), userID(r), "file.revert", "file", fileID,
		`{"to_version":`+strconv.Itoa(int(body.Version))+`}`)
	writeJSON(w, http.StatusOK, map[string]any{"version": versionJSON(resp.GetNewVersion())})
}

func (g *gateway) handleCompare(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	to, _ := strconv.Atoi(r.URL.Query().Get("to"))
	resp, err := g.versions.CompareVersions(r.Context(), &versionv1.CompareVersionsRequest{
		FileId: r.PathValue("id"), FromVersion: int32(from), ToVersion: int32(to),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	lines := make([]map[string]string, 0, len(resp.GetLines()))
	for _, l := range resp.GetLines() {
		lines = append(lines, map[string]string{"op": l.GetOp(), "text": l.GetText()})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"binary":  resp.GetBinary(),
		"added":   resp.GetAdded(),
		"removed": resp.GetRemoved(),
		"lines":   lines,
	})
}

func versionJSON(v *versionv1.Version) map[string]any {
	return map[string]any{
		"id": v.GetId(), "file_id": v.GetFileId(), "version_number": v.GetVersionNumber(),
		"sha256": v.GetSha256Hash(), "size": v.GetSize(), "uploader_id": v.GetUploaderId(),
		"message": v.GetMessage(), "created_at": v.GetCreatedAt(),
	}
}
