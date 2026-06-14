package main

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	versionv1 "github.com/koz/filevault/gen/version/v1"
	"github.com/koz/filevault/internal/blobstore"
	"github.com/koz/filevault/internal/textdiff"
)

// Server implements versionv1.VersionServiceServer.
type Server struct {
	versionv1.UnimplementedVersionServiceServer
	db    *pgxpool.Pool
	blobs *blobstore.Store
}

// NewServer builds the version gRPC service.
func NewServer(db *pgxpool.Pool, blobs *blobstore.Store) *Server {
	return &Server{db: db, blobs: blobs}
}

// GetFileHistory returns every version of a file, newest first.
func (s *Server) GetFileHistory(ctx context.Context, req *versionv1.GetFileHistoryRequest) (*versionv1.GetFileHistoryResponse, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id, file_id, version_number, sha256_hash, size, uploader_id, message, created_at::text
		 FROM file_versions WHERE file_id = $1 ORDER BY version_number DESC`,
		req.GetFileId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "history: %v", err)
	}
	defer rows.Close()

	var out []*versionv1.Version
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "scan: %v", err)
		}
		out = append(out, v)
	}
	return &versionv1.GetFileHistoryResponse{Versions: out}, nil
}

// GetVersion returns a single version's metadata.
func (s *Server) GetVersion(ctx context.Context, req *versionv1.GetVersionRequest) (*versionv1.Version, error) {
	row := s.db.QueryRow(ctx,
		`SELECT id, file_id, version_number, sha256_hash, size, uploader_id, message, created_at::text
		 FROM file_versions WHERE file_id = $1 AND version_number = $2`,
		req.GetFileId(), req.GetVersionNumber())
	v, err := scanVersion(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "version not found")
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "get version: %v", err)
	}
	return v, nil
}

// RevertToVersion creates a new version whose content equals an older
// version, preserving full history (a revert is itself a new version).
func (s *Server) RevertToVersion(ctx context.Context, req *versionv1.RevertToVersionRequest) (*versionv1.RevertToVersionResponse, error) {
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "begin: %v", err)
	}
	defer tx.Rollback(ctx)

	var hash, storagePath string
	var size int64
	err = tx.QueryRow(ctx,
		`SELECT sha256_hash, size, storage_path FROM file_versions
		 WHERE file_id = $1 AND version_number = $2`,
		req.GetFileId(), req.GetVersionNumber()).Scan(&hash, &size, &storagePath)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "target version not found")
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "read target: %v", err)
	}

	var next int
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(version_number),0)+1 FROM file_versions WHERE file_id = $1`,
		req.GetFileId()).Scan(&next); err != nil {
		return nil, status.Errorf(codes.Internal, "next version: %v", err)
	}

	msg := "Reverted to version " + strconv.Itoa(int(req.GetVersionNumber()))
	var newID, createdAt string
	err = tx.QueryRow(ctx,
		`INSERT INTO file_versions
		   (file_id, version_number, sha256_hash, size, storage_path, uploader_id, message)
		 VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, created_at::text`,
		req.GetFileId(), next, hash, size, storagePath, req.GetUserId(), msg).
		Scan(&newID, &createdAt)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert revert version: %v", err)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE files SET sha256_hash=$1, size=$2, updated_at=now() WHERE id=$3`,
		hash, size, req.GetFileId()); err != nil {
		return nil, status.Errorf(codes.Internal, "update file: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, status.Errorf(codes.Internal, "commit: %v", err)
	}

	return &versionv1.RevertToVersionResponse{
		NewVersion: &versionv1.Version{
			Id: newID, FileId: req.GetFileId(), VersionNumber: int32(next),
			Sha256Hash: hash, Size: size, UploaderId: req.GetUserId(),
			Message: msg, CreatedAt: createdAt,
		},
	}, nil
}

// CompareVersions returns a line diff between two versions of a file.
func (s *Server) CompareVersions(ctx context.Context, req *versionv1.CompareVersionsRequest) (*versionv1.CompareVersionsResponse, error) {
	fromPath, err := s.storagePath(ctx, req.GetFileId(), req.GetFromVersion())
	if err != nil {
		return nil, err
	}
	toPath, err := s.storagePath(ctx, req.GetFileId(), req.GetToVersion())
	if err != nil {
		return nil, err
	}

	fromContent, err := s.blobs.Get(fromPath)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "read from blob: %v", err)
	}
	toContent, err := s.blobs.Get(toPath)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "read to blob: %v", err)
	}

	binary, lines, added, removed := textdiff.Diff(fromContent, toContent)
	resp := &versionv1.CompareVersionsResponse{Binary: binary, Added: int32(added), Removed: int32(removed)}
	for _, l := range lines {
		resp.Lines = append(resp.Lines, &versionv1.DiffLine{Op: l.Op, Text: l.Text})
	}
	return resp, nil
}

func (s *Server) storagePath(ctx context.Context, fileID string, version int32) (string, error) {
	var path string
	err := s.db.QueryRow(ctx,
		`SELECT storage_path FROM file_versions WHERE file_id = $1 AND version_number = $2`,
		fileID, version).Scan(&path)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", status.Errorf(codes.NotFound, "version %d not found", version)
	}
	if err != nil {
		return "", status.Errorf(codes.Internal, "lookup version %d: %v", version, err)
	}
	return path, nil
}

func scanVersion(row pgx.Row) (*versionv1.Version, error) {
	var v versionv1.Version
	if err := row.Scan(&v.Id, &v.FileId, &v.VersionNumber, &v.Sha256Hash,
		&v.Size, &v.UploaderId, &v.Message, &v.CreatedAt); err != nil {
		return nil, err
	}
	return &v, nil
}
