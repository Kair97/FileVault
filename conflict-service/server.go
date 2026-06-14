package main

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	conflictv1 "github.com/koz/filevault/gen/conflict/v1"
)

// Server implements conflictv1.ConflictServiceServer using optimistic
// concurrency control: a base-version check plus advisory file locks.
type Server struct {
	conflictv1.UnimplementedConflictServiceServer
	db *pgxpool.Pool
}

// NewServer builds the conflict gRPC service.
func NewServer(db *pgxpool.Pool) *Server { return &Server{db: db} }

// CheckConflict reports whether the base version the client edited is still
// the latest, and whether the file is locked by someone else.
func (s *Server) CheckConflict(ctx context.Context, req *conflictv1.CheckConflictRequest) (*conflictv1.CheckConflictResponse, error) {
	var lockedBy *string
	var latest int32
	err := s.db.QueryRow(ctx,
		`SELECT f.locked_by::text,
		        (SELECT COALESCE(MAX(version_number),0) FROM file_versions v WHERE v.file_id = f.id)
		 FROM files f WHERE f.id = $1`, req.GetFileId()).Scan(&lockedBy, &latest)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "file not found")
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "check conflict: %v", err)
	}

	holder := ""
	if lockedBy != nil {
		holder = *lockedBy
	}
	conflict, lockBlocker, reason := evaluateConflict(latest, req.GetBaseVersion(), holder, req.GetUserId())
	return &conflictv1.CheckConflictResponse{
		Conflict:      conflict,
		LatestVersion: latest,
		LockedBy:      lockBlocker,
		Reason:        reason,
	}, nil
}

// evaluateConflict is the pure decision logic behind CheckConflict. A conflict
// exists when the file is locked by someone else, or when the client's base
// version is no longer the latest. lockBlocker is the foreign lock holder, if
// any.
func evaluateConflict(latest, base int32, lockedBy, userID string) (conflict bool, lockBlocker, reason string) {
	if lockedBy != "" && lockedBy != userID {
		return true, lockedBy, "file is locked by another user"
	}
	if base != latest {
		return true, "", "a newer version exists; your edit is based on an outdated version"
	}
	return false, "", "no conflict"
}

// LockFile acquires an exclusive lock; succeeds if the file is unlocked or
// already locked by the same user.
func (s *Server) LockFile(ctx context.Context, req *conflictv1.LockFileRequest) (*conflictv1.LockResponse, error) {
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	var lockedBy, lockedAt string
	err := s.db.QueryRow(ctx,
		`UPDATE files SET locked_by = $2, locked_at = now()
		 WHERE id = $1 AND (locked_by IS NULL OR locked_by = $2)
		 RETURNING locked_by::text, locked_at::text`,
		req.GetFileId(), req.GetUserId()).Scan(&lockedBy, &lockedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// Either the file does not exist or it is locked by someone else.
		var holder *string
		if e := s.db.QueryRow(ctx, `SELECT locked_by::text FROM files WHERE id = $1`, req.GetFileId()).Scan(&holder); e != nil {
			return nil, status.Error(codes.NotFound, "file not found")
		}
		h := ""
		if holder != nil {
			h = *holder
		}
		return &conflictv1.LockResponse{Locked: false, LockedBy: h}, nil
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "lock file: %v", err)
	}
	return &conflictv1.LockResponse{Locked: true, LockedBy: lockedBy, LockedAt: lockedAt}, nil
}

// UnlockFile releases a lock held by the requesting user.
func (s *Server) UnlockFile(ctx context.Context, req *conflictv1.UnlockFileRequest) (*conflictv1.LockResponse, error) {
	tag, err := s.db.Exec(ctx,
		`UPDATE files SET locked_by = NULL, locked_at = NULL
		 WHERE id = $1 AND locked_by = $2`,
		req.GetFileId(), req.GetUserId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "unlock file: %v", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, status.Error(codes.FailedPrecondition, "file is not locked by this user")
	}
	return &conflictv1.LockResponse{Locked: false}, nil
}

// ResolveConflict clears any lock and reports the current latest version. The
// strategy ("ours"/"theirs"/"manual") is recorded by the caller's audit log.
func (s *Server) ResolveConflict(ctx context.Context, req *conflictv1.ResolveConflictRequest) (*conflictv1.ResolveConflictResponse, error) {
	var latest int32
	err := s.db.QueryRow(ctx,
		`SELECT COALESCE(MAX(version_number),0) FROM file_versions WHERE file_id = $1`,
		req.GetFileId()).Scan(&latest)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "resolve: %v", err)
	}
	if _, err := s.db.Exec(ctx,
		`UPDATE files SET locked_by = NULL, locked_at = NULL WHERE id = $1`,
		req.GetFileId()); err != nil {
		return nil, status.Errorf(codes.Internal, "clear lock: %v", err)
	}
	return &conflictv1.ResolveConflictResponse{Resolved: true, LatestVersion: latest}, nil
}
