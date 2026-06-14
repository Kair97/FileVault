package main

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "github.com/koz/filevault/gen/auth/v1"
	"github.com/koz/filevault/internal/token"
)

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// Server implements authv1.AuthServiceServer backed by Postgres.
type Server struct {
	authv1.UnimplementedAuthServiceServer
	db     *pgxpool.Pool
	tokens *token.Manager
}

// NewServer builds the auth gRPC service.
func NewServer(db *pgxpool.Pool, tokens *token.Manager) *Server {
	return &Server{db: db, tokens: tokens}
}

// Register creates a new user, hashes the password and returns a signed JWT.
func (s *Server) Register(ctx context.Context, req *authv1.RegisterRequest) (*authv1.AuthResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))
	name := strings.TrimSpace(req.GetName())
	if !emailRe.MatchString(email) {
		return nil, status.Error(codes.InvalidArgument, "invalid email address")
	}
	if len(req.GetPassword()) < 8 {
		return nil, status.Error(codes.InvalidArgument, "password must be at least 8 characters")
	}
	if name == "" {
		name = strings.Split(email, "@")[0]
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.GetPassword()), bcrypt.DefaultCost)
	if err != nil {
		return nil, status.Error(codes.Internal, "could not hash password")
	}

	var id, createdAt string
	err = s.db.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, name)
		 VALUES ($1, $2, $3)
		 RETURNING id, created_at::text`,
		email, string(hash), name).Scan(&id, &createdAt)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, status.Error(codes.AlreadyExists, "email already registered")
		}
		return nil, status.Errorf(codes.Internal, "create user: %v", err)
	}

	tok, err := s.tokens.Issue(id, email)
	if err != nil {
		return nil, status.Error(codes.Internal, "could not issue token")
	}
	return &authv1.AuthResponse{
		Token: tok,
		User:  &authv1.User{Id: id, Email: email, Name: name, CreatedAt: createdAt},
	}, nil
}

// Login verifies credentials and returns a signed JWT.
func (s *Server) Login(ctx context.Context, req *authv1.LoginRequest) (*authv1.AuthResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))

	var (
		id, name, hash, createdAt string
	)
	err := s.db.QueryRow(ctx,
		`SELECT id, name, password_hash, created_at::text FROM users WHERE email = $1`,
		email).Scan(&id, &name, &hash, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.Unauthenticated, "invalid email or password")
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "lookup user: %v", err)
	}

	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.GetPassword())) != nil {
		return nil, status.Error(codes.Unauthenticated, "invalid email or password")
	}

	tok, err := s.tokens.Issue(id, email)
	if err != nil {
		return nil, status.Error(codes.Internal, "could not issue token")
	}
	return &authv1.AuthResponse{
		Token: tok,
		User:  &authv1.User{Id: id, Email: email, Name: name, CreatedAt: createdAt},
	}, nil
}

// ValidateToken verifies a JWT and returns the embedded identity.
func (s *Server) ValidateToken(ctx context.Context, req *authv1.ValidateTokenRequest) (*authv1.ValidateTokenResponse, error) {
	claims, err := s.tokens.Parse(req.GetToken())
	if err != nil {
		return &authv1.ValidateTokenResponse{Valid: false}, nil
	}
	return &authv1.ValidateTokenResponse{
		Valid:  true,
		UserId: claims.Subject,
		Email:  claims.Email,
	}, nil
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "23505")
}
