// Command file-service is the FileVault file microservice: upload, download,
// listing and metadata with SHA-256 content-addressed deduplication.
package main

import (
	"context"
	"log"

	"google.golang.org/grpc"

	filev1 "github.com/koz/filevault/gen/file/v1"
	"github.com/koz/filevault/internal/blobstore"
	"github.com/koz/filevault/internal/config"
	"github.com/koz/filevault/internal/database"
	"github.com/koz/filevault/internal/grpcserve"
)

func main() {
	ctx := context.Background()

	pool, err := database.NewPool(ctx, config.MustGet("DATABASE_URL"))
	if err != nil {
		log.Fatalf("file-service: database: %v", err)
	}
	defer pool.Close()

	blobs, err := blobstore.New(config.Get("STORAGE_PATH", "/storage"))
	if err != nil {
		log.Fatalf("file-service: storage: %v", err)
	}

	srv := NewServer(pool, blobs)
	port := config.Get("GRPC_PORT", config.Get("FILE_GRPC_PORT", "50052"))
	if err := grpcserve.Run("file-service", port, func(g *grpc.Server) {
		filev1.RegisterFileServiceServer(g, srv)
	}); err != nil {
		log.Fatalf("file-service: %v", err)
	}
}
