// Command version-service is the FileVault version-control microservice:
// history, single-version retrieval, revert and diff.
package main

import (
	"context"
	"log"

	"google.golang.org/grpc"

	versionv1 "github.com/koz/filevault/gen/version/v1"
	"github.com/koz/filevault/internal/blobstore"
	"github.com/koz/filevault/internal/config"
	"github.com/koz/filevault/internal/database"
	"github.com/koz/filevault/internal/grpcserve"
)

func main() {
	ctx := context.Background()

	pool, err := database.NewPool(ctx, config.MustGet("DATABASE_URL"))
	if err != nil {
		log.Fatalf("version-service: database: %v", err)
	}
	defer pool.Close()

	blobs, err := blobstore.New(config.Get("STORAGE_PATH", "/storage"))
	if err != nil {
		log.Fatalf("version-service: storage: %v", err)
	}

	srv := NewServer(pool, blobs)
	port := config.Get("GRPC_PORT", config.Get("VERSION_GRPC_PORT", "50053"))
	if err := grpcserve.Run("version-service", port, func(g *grpc.Server) {
		versionv1.RegisterVersionServiceServer(g, srv)
	}); err != nil {
		log.Fatalf("version-service: %v", err)
	}
}
