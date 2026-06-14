// Package grpcserve holds the shared boilerplate for standing up a gRPC
// service: listen, serve, and shut down gracefully on SIGINT/SIGTERM.
package grpcserve

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"
)

// Run starts a gRPC server on the given port. register is called with the
// server so the caller can attach its service implementation. Run blocks
// until a termination signal arrives, then stops the server gracefully.
func Run(name, port string, register func(*grpc.Server)) error {
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return fmt.Errorf("listen on :%s: %w", port, err)
	}

	srv := grpc.NewServer(grpc.UnaryInterceptor(loggingInterceptor(name)))
	register(srv)

	go func() {
		log.Printf("[%s] gRPC listening on :%s", name, port)
		if serveErr := srv.Serve(lis); serveErr != nil {
			log.Printf("[%s] serve error: %v", name, serveErr)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Printf("[%s] shutting down", name)
	srv.GracefulStop()
	return nil
}

func loggingInterceptor(name string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		resp, err := handler(ctx, req)
		if err != nil {
			log.Printf("[%s] %s error: %v", name, info.FullMethod, err)
		} else {
			log.Printf("[%s] %s ok", name, info.FullMethod)
		}
		return resp, err
	}
}
