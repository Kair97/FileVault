package main

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	filev1 "github.com/koz/filevault/gen/file/v1"
	"github.com/koz/filevault/internal/blobstore"
)

// Server implements filev1.FileServiceServer.
type Server struct {
	filev1.UnimplementedFileServiceServer
	db    *pgxpool.Pool
	blobs *blobstore.Store
}

// NewServer builds the file gRPC service.
func NewServer(db *pgxpool.Pool, blobs *blobstore.Store) *Server {
	return &Server{db: db, blobs: blobs}
}

// UploadFile stores content (deduplicated by SHA-256) and records a new file
// or a new version of an existing file.
func (s *Server) UploadFile(ctx context.Context, req *filev1.UploadFileRequest) (*filev1.UploadFileResponse, error) {
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	if len(req.GetContent()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "empty file content")
	}

	hash := blobstore.Hash(req.GetContent())
	storagePath, dedup, err := s.blobs.Put(req.GetContent())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "store blob: %v", err)
	}
	size := int64(len(req.GetContent()))
	mime := req.GetMimeType()
	if mime == "" {
		mime = "application/octet-stream"
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "begin tx: %v", err)
	}
	defer tx.Rollback(ctx)

	var fileID string
	var versionNumber int

	if req.GetFileId() == "" {
		// New file: create the files row and version 1.
		name := strings.TrimSpace(req.GetName())
		if name == "" {
			return nil, status.Error(codes.InvalidArgument, "file name is required")
		}
		var teamID any
		if req.GetTeamId() != "" {
			teamID = req.GetTeamId()
		}
		err = tx.QueryRow(ctx,
			`INSERT INTO files (name, owner_id, team_id, sha256_hash, size, mime_type)
			 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			name, req.GetUserId(), teamID, hash, size, mime).Scan(&fileID)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "create file: %v", err)
		}
		versionNumber = 1
	} else {
		// Existing file: append a new version.
		fileID = req.GetFileId()
		var current int
		err = tx.QueryRow(ctx,
			`SELECT COALESCE(MAX(version_number), 0) FROM file_versions WHERE file_id = $1`,
			fileID).Scan(&current)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "read versions: %v", err)
		}
		if current == 0 {
			return nil, status.Error(codes.NotFound, "file not found")
		}
		versionNumber = current + 1
		_, err = tx.Exec(ctx,
			`UPDATE files SET sha256_hash = $1, size = $2, mime_type = $3, updated_at = now()
			 WHERE id = $4`,
			hash, size, mime, fileID)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "update file: %v", err)
		}
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO file_versions
		   (file_id, version_number, sha256_hash, size, storage_path, uploader_id, message)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		fileID, versionNumber, hash, size, storagePath, req.GetUserId(), req.GetMessage())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert version: %v", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, status.Errorf(codes.Internal, "commit: %v", err)
	}

	meta, err := s.loadMetadata(ctx, fileID)
	if err != nil {
		return nil, err
	}
	return &filev1.UploadFileResponse{
		File:          meta,
		VersionNumber: int32(versionNumber),
		Deduplicated:  dedup,
	}, nil
}

// DownloadFile returns the bytes of a specific version (0 => latest).
func (s *Server) DownloadFile(ctx context.Context, req *filev1.DownloadFileRequest) (*filev1.DownloadFileResponse, error) {
	var (
		name, mime, storagePath string
		versionNumber           int
	)
	q := `SELECT f.name, f.mime_type, v.storage_path, v.version_number
	      FROM file_versions v JOIN files f ON f.id = v.file_id
	      WHERE v.file_id = $1`
	var row pgx.Row
	if req.GetVersionNumber() > 0 {
		row = s.db.QueryRow(ctx, q+` AND v.version_number = $2`, req.GetFileId(), req.GetVersionNumber())
	} else {
		row = s.db.QueryRow(ctx, q+` ORDER BY v.version_number DESC LIMIT 1`, req.GetFileId())
	}
	if err := row.Scan(&name, &mime, &storagePath, &versionNumber); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, status.Error(codes.NotFound, "file or version not found")
		}
		return nil, status.Errorf(codes.Internal, "lookup version: %v", err)
	}

	content, err := s.blobs.Get(storagePath)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "read blob: %v", err)
	}
	return &filev1.DownloadFileResponse{
		Name:          name,
		MimeType:      mime,
		Content:       content,
		VersionNumber: int32(versionNumber),
	}, nil
}

// DeleteFile removes a file and its versions (blobs are retained because they
// may be shared with other files via deduplication).
func (s *Server) DeleteFile(ctx context.Context, req *filev1.DeleteFileRequest) (*filev1.DeleteFileResponse, error) {
	tag, err := s.db.Exec(ctx,
		`DELETE FROM files WHERE id = $1 AND owner_id = $2`,
		req.GetFileId(), req.GetUserId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "delete file: %v", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, status.Error(codes.NotFound, "file not found or not owned by user")
	}
	return &filev1.DeleteFileResponse{Deleted: true}, nil
}

// ListFiles returns files the user owns, has explicit permission on, or can
// see through team membership.
func (s *Server) ListFiles(ctx context.Context, req *filev1.ListFilesRequest) (*filev1.ListFilesResponse, error) {
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	args := []any{req.GetUserId()}
	q := `
	  SELECT DISTINCT f.id, f.name, f.owner_id, COALESCE(f.team_id::text, ''),
	         f.sha256_hash, f.size, f.mime_type,
	         COALESCE(f.locked_by::text, ''),
	         f.created_at::text, f.updated_at::text,
	         (SELECT COALESCE(MAX(version_number),0) FROM file_versions v WHERE v.file_id = f.id)
	  FROM files f
	  LEFT JOIN permissions p ON p.file_id = f.id AND p.user_id = $1
	  LEFT JOIN team_members tm ON tm.team_id = f.team_id AND tm.user_id = $1
	  WHERE (f.owner_id = $1 OR p.user_id IS NOT NULL OR tm.user_id IS NOT NULL)`
	if req.GetTeamId() != "" {
		args = append(args, req.GetTeamId())
		q += ` AND f.team_id = $` + strconv.Itoa(len(args))
	}
	if req.GetQuery() != "" {
		args = append(args, "%"+req.GetQuery()+"%")
		q += ` AND f.name ILIKE $` + strconv.Itoa(len(args))
	}
	// With SELECT DISTINCT the ORDER BY expression must appear in the select
	// list, so we order by the same cast we project (ISO text sorts chronologically).
	q += ` ORDER BY f.updated_at::text DESC`

	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list files: %v", err)
	}
	defer rows.Close()

	var out []*filev1.FileMetadata
	for rows.Next() {
		var m filev1.FileMetadata
		var latest int32
		if err := rows.Scan(&m.Id, &m.Name, &m.OwnerId, &m.TeamId, &m.Sha256Hash,
			&m.Size, &m.MimeType, &m.LockedBy, &m.CreatedAt, &m.UpdatedAt, &latest); err != nil {
			return nil, status.Errorf(codes.Internal, "scan file: %v", err)
		}
		m.LatestVersion = latest
		out = append(out, &m)
	}
	return &filev1.ListFilesResponse{Files: out}, nil
}

// GetFileMetadata returns metadata for a single file.
func (s *Server) GetFileMetadata(ctx context.Context, req *filev1.GetFileMetadataRequest) (*filev1.FileMetadata, error) {
	return s.loadMetadata(ctx, req.GetFileId())
}

func (s *Server) loadMetadata(ctx context.Context, fileID string) (*filev1.FileMetadata, error) {
	var m filev1.FileMetadata
	var latest int32
	err := s.db.QueryRow(ctx,
		`SELECT f.id, f.name, f.owner_id, COALESCE(f.team_id::text,''),
		        f.sha256_hash, f.size, f.mime_type, COALESCE(f.locked_by::text,''),
		        f.created_at::text, f.updated_at::text,
		        (SELECT COALESCE(MAX(version_number),0) FROM file_versions v WHERE v.file_id = f.id)
		 FROM files f WHERE f.id = $1`, fileID).
		Scan(&m.Id, &m.Name, &m.OwnerId, &m.TeamId, &m.Sha256Hash, &m.Size,
			&m.MimeType, &m.LockedBy, &m.CreatedAt, &m.UpdatedAt, &latest)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "file not found")
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load metadata: %v", err)
	}
	m.LatestVersion = latest
	return &m, nil
}
