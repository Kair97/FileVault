// Command conflict-service is the FileVault concurrency microservice:
// optimistic conflict detection and file locking.
package main

import (
	"context"
	"log"

	"google.golang.org/grpc"

	conflictv1 "github.com/koz/filevault/gen/conflict/v1"
	"github.com/koz/filevault/internal/config"
	"github.com/koz/filevault/internal/database"
	"github.com/koz/filevault/internal/grpcserve"
)

func main() {
	ctx := context.Background()

	pool, err := database.NewPool(ctx, config.MustGet("DATABASE_URL"))
	if err != nil {
		log.Fatalf("conflict-service: database: %v", err)
	}
	defer pool.Close()

	srv := NewServer(pool)
	port := config.Get("GRPC_PORT", config.Get("CONFLICT_GRPC_PORT", "50055"))
	if err := grpcserve.Run("conflict-service", port, func(g *grpc.Server) {
		conflictv1.RegisterConflictServiceServer(g, srv)
	}); err != nil {
		log.Fatalf("conflict-service: %v", err)
	}
}
