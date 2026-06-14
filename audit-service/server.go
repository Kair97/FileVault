package main

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	auditv1 "github.com/koz/filevault/gen/audit/v1"
)

// Server implements auditv1.AuditServiceServer. Audit rows are append-only.
type Server struct {
	auditv1.UnimplementedAuditServiceServer
	db *pgxpool.Pool
}

// NewServer builds the audit gRPC service.
func NewServer(db *pgxpool.Pool) *Server { return &Server{db: db} }

// LogAction writes an immutable audit entry.
func (s *Server) LogAction(ctx context.Context, req *auditv1.LogActionRequest) (*auditv1.LogActionResponse, error) {
	if req.GetAction() == "" || req.GetResourceType() == "" {
		return nil, status.Error(codes.InvalidArgument, "action and resource_type are required")
	}
	metadata := strings.TrimSpace(req.GetMetadata())
	if metadata == "" {
		metadata = "{}"
	}

	var userID any
	if req.GetUserId() != "" {
		userID = req.GetUserId()
	}

	var id string
	err := s.db.QueryRow(ctx,
		`INSERT INTO audit_logs (user_id, action, resource_type, resource_id, metadata)
		 VALUES ($1, $2, $3, $4, $5::jsonb) RETURNING id`,
		userID, req.GetAction(), req.GetResourceType(), req.GetResourceId(), metadata).Scan(&id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "log action: %v", err)
	}
	return &auditv1.LogActionResponse{Id: id}, nil
}

// GetAuditLog returns recent entries, optionally filtered by resource/action.
func (s *Server) GetAuditLog(ctx context.Context, req *auditv1.GetAuditLogRequest) (*auditv1.GetAuditLogResponse, error) {
	var args []any
	conds := []string{"1=1"}
	add := func(col, val string) {
		if val != "" {
			args = append(args, val)
			conds = append(conds, col+" = $"+strconv.Itoa(len(args)))
		}
	}
	add("a.resource_type", req.GetResourceType())
	add("a.resource_id", req.GetResourceId())
	add("a.action", req.GetAction())

	limit := int(req.GetLimit())
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	args = append(args, limit)

	q := `SELECT a.id, COALESCE(a.user_id::text,''), COALESCE(u.name,'system'),
	             a.action, a.resource_type, a.resource_id,
	             a.metadata::text, a.created_at::text
	      FROM audit_logs a LEFT JOIN users u ON u.id = a.user_id
	      WHERE ` + strings.Join(conds, " AND ") +
		` ORDER BY a.created_at DESC LIMIT $` + strconv.Itoa(len(args))

	return s.query(ctx, q, args...)
}

// GetUserActivity returns recent entries for a single user.
func (s *Server) GetUserActivity(ctx context.Context, req *auditv1.GetUserActivityRequest) (*auditv1.GetAuditLogResponse, error) {
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	limit := int(req.GetLimit())
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT a.id, COALESCE(a.user_id::text,''), COALESCE(u.name,'system'),
	             a.action, a.resource_type, a.resource_id,
	             a.metadata::text, a.created_at::text
	      FROM audit_logs a LEFT JOIN users u ON u.id = a.user_id
	      WHERE a.user_id = $1 ORDER BY a.created_at DESC LIMIT $2`
	return s.query(ctx, q, req.GetUserId(), limit)
}

func (s *Server) query(ctx context.Context, q string, args ...any) (*auditv1.GetAuditLogResponse, error) {
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "query audit log: %v", err)
	}
	defer rows.Close()

	var out []*auditv1.AuditEntry
	for rows.Next() {
		var e auditv1.AuditEntry
		if err := rows.Scan(&e.Id, &e.UserId, &e.UserName, &e.Action,
			&e.ResourceType, &e.ResourceId, &e.Metadata, &e.CreatedAt); err != nil {
			return nil, status.Errorf(codes.Internal, "scan entry: %v", err)
		}
		out = append(out, &e)
	}
	return &auditv1.GetAuditLogResponse{Entries: out}, nil
}
