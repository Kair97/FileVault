// Command api-gateway is the FileVault HTTP edge: it translates REST calls
// from the browser into gRPC calls to the backend microservices, enforces
// JWT auth, logs requests, and serves the static frontend.
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/koz/filevault/internal/config"
	"github.com/koz/filevault/internal/token"
)

func main() {
	tokens := token.NewManager(config.MustGet("JWT_SECRET"), config.GetInt("JWT_TTL_HOURS", 24))

	g, err := newGateway(tokens, serviceAddrs{
		auth:     config.Get("AUTH_SERVICE_ADDR", "localhost:50051"),
		file:     config.Get("FILE_SERVICE_ADDR", "localhost:50052"),
		version:  config.Get("VERSION_SERVICE_ADDR", "localhost:50053"),
		team:     config.Get("TEAM_SERVICE_ADDR", "localhost:50054"),
		conflict: config.Get("CONFLICT_SERVICE_ADDR", "localhost:50055"),
		audit:    config.Get("AUDIT_SERVICE_ADDR", "localhost:50056"),
	})
	if err != nil {
		log.Fatalf("api-gateway: %v", err)
	}
	defer g.close()

	handler := recoverer(logging(g.routes()))

	port := config.Get("GATEWAY_PORT", "8080")
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("api-gateway: HTTP listening on :%s", port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("api-gateway: server error: %v", err)
	}
}
