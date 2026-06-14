// Command team-service is the FileVault team microservice: teams, members
// and role management.
package main

import (
	"context"
	"log"

	"google.golang.org/grpc"

	teamv1 "github.com/koz/filevault/gen/team/v1"
	"github.com/koz/filevault/internal/config"
	"github.com/koz/filevault/internal/database"
	"github.com/koz/filevault/internal/grpcserve"
)

func main() {
	ctx := context.Background()

	pool, err := database.NewPool(ctx, config.MustGet("DATABASE_URL"))
	if err != nil {
		log.Fatalf("team-service: database: %v", err)
	}
	defer pool.Close()

	srv := NewServer(pool)
	port := config.Get("GRPC_PORT", config.Get("TEAM_GRPC_PORT", "50054"))
	if err := grpcserve.Run("team-service", port, func(g *grpc.Server) {
		teamv1.RegisterTeamServiceServer(g, srv)
	}); err != nil {
		log.Fatalf("team-service: %v", err)
	}
}
