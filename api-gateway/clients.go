package main

import (
	"context"
	"fmt"
	"log"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	auditv1 "github.com/koz/filevault/gen/audit/v1"
	authv1 "github.com/koz/filevault/gen/auth/v1"
	conflictv1 "github.com/koz/filevault/gen/conflict/v1"
	filev1 "github.com/koz/filevault/gen/file/v1"
	teamv1 "github.com/koz/filevault/gen/team/v1"
	versionv1 "github.com/koz/filevault/gen/version/v1"
	"github.com/koz/filevault/internal/token"
)

// gateway holds the gRPC clients and shared state for the HTTP API.
type gateway struct {
	tokens *token.Manager

	auth     authv1.AuthServiceClient
	files    filev1.FileServiceClient
	versions versionv1.VersionServiceClient
	teams    teamv1.TeamServiceClient
	conflict conflictv1.ConflictServiceClient
	audit    auditv1.AuditServiceClient

	conns []*grpc.ClientConn
}

// serviceAddrs holds the gRPC dial targets for every backend service.
type serviceAddrs struct {
	auth, file, version, team, conflict, audit string
}

// newGateway dials every backend service and returns a wired gateway.
func newGateway(tokens *token.Manager, addrs serviceAddrs) (*gateway, error) {
	g := &gateway{tokens: tokens}

	dial := func(name, addr string) (*grpc.ClientConn, error) {
		conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return nil, fmt.Errorf("dial %s at %s: %w", name, addr, err)
		}
		g.conns = append(g.conns, conn)
		log.Printf("gateway: connected to %s (%s)", name, addr)
		return conn, nil
	}

	authConn, err := dial("auth-service", addrs.auth)
	if err != nil {
		return nil, err
	}
	fileConn, err := dial("file-service", addrs.file)
	if err != nil {
		return nil, err
	}
	versionConn, err := dial("version-service", addrs.version)
	if err != nil {
		return nil, err
	}
	teamConn, err := dial("team-service", addrs.team)
	if err != nil {
		return nil, err
	}
	conflictConn, err := dial("conflict-service", addrs.conflict)
	if err != nil {
		return nil, err
	}
	auditConn, err := dial("audit-service", addrs.audit)
	if err != nil {
		return nil, err
	}

	g.auth = authv1.NewAuthServiceClient(authConn)
	g.files = filev1.NewFileServiceClient(fileConn)
	g.versions = versionv1.NewVersionServiceClient(versionConn)
	g.teams = teamv1.NewTeamServiceClient(teamConn)
	g.conflict = conflictv1.NewConflictServiceClient(conflictConn)
	g.audit = auditv1.NewAuditServiceClient(auditConn)
	return g, nil
}

// close tears down all gRPC connections.
func (g *gateway) close() {
	for _, c := range g.conns {
		_ = c.Close()
	}
}

// logAudit records an action best-effort; audit failures never block the
// caller's request.
func (g *gateway) logAudit(ctx context.Context, uid, action, resourceType, resourceID, metadata string) {
	if metadata == "" {
		metadata = "{}"
	}
	_, err := g.audit.LogAction(ctx, &auditv1.LogActionRequest{
		UserId: uid, Action: action, ResourceType: resourceType,
		ResourceId: resourceID, Metadata: metadata,
	})
	if err != nil {
		log.Printf("gateway: audit log failed (%s %s): %v", action, resourceType, err)
	}
}
