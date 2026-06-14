// Command auth-service is the FileVault authentication microservice. It
// exposes the AuthService gRPC API (Register, Login, ValidateToken).
package main

import (
	"context"
	"log"

	"google.golang.org/grpc"

	authv1 "github.com/koz/filevault/gen/auth/v1"
	"github.com/koz/filevault/internal/config"
	"github.com/koz/filevault/internal/database"
	"github.com/koz/filevault/internal/grpcserve"
	"github.com/koz/filevault/internal/token"
)

func main() {
	ctx := context.Background()

	pool, err := database.NewPool(ctx, config.MustGet("DATABASE_URL"))
	if err != nil {
		log.Fatalf("auth-service: database: %v", err)
	}
	defer pool.Close()

	tokens := token.NewManager(config.MustGet("JWT_SECRET"), config.GetInt("JWT_TTL_HOURS", 24))
	srv := NewServer(pool, tokens)

	port := config.Get("GRPC_PORT", config.Get("AUTH_GRPC_PORT", "50051"))
	if err := grpcserve.Run("auth-service", port, func(g *grpc.Server) {
		authv1.RegisterAuthServiceServer(g, srv)
	}); err != nil {
		log.Fatalf("auth-service: %v", err)
	}
}
