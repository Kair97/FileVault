// Command audit-service is the FileVault audit microservice: append-only
// action logging and activity queries.
package main

import (
	"context"
	"log"

	"google.golang.org/grpc"

	auditv1 "github.com/koz/filevault/gen/audit/v1"
	"github.com/koz/filevault/internal/config"
	"github.com/koz/filevault/internal/database"
	"github.com/koz/filevault/internal/grpcserve"
)

func main() {
	ctx := context.Background()

	pool, err := database.NewPool(ctx, config.MustGet("DATABASE_URL"))
	if err != nil {
		log.Fatalf("audit-service: database: %v", err)
	}
	defer pool.Close()

	srv := NewServer(pool)
	port := config.Get("GRPC_PORT", config.Get("AUDIT_GRPC_PORT", "50056"))
	if err := grpcserve.Run("audit-service", port, func(g *grpc.Server) {
		auditv1.RegisterAuditServiceServer(g, srv)
	}); err != nil {
		log.Fatalf("audit-service: %v", err)
	}
}
