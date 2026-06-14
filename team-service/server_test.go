package main

import (
	"context"
	"testing"

	teamv1 "github.com/koz/filevault/gen/team/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestValidRoles(t *testing.T) {
	for _, r := range []string{"viewer", "editor", "admin"} {
		if !validRoles[r] {
			t.Errorf("%q should be a valid role", r)
		}
	}
	for _, r := range []string{"owner", "guest", "", "ADMIN"} {
		if validRoles[r] {
			t.Errorf("%q should not be a valid role", r)
		}
	}
}

func TestCreateTeam_RejectsEmptyName(t *testing.T) {
	s := NewServer(nil) // validation runs before any DB access
	_, err := s.CreateTeam(context.Background(), &teamv1.CreateTeamRequest{Name: "  ", OwnerId: "u1"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}

func TestCreateTeam_RejectsMissingOwner(t *testing.T) {
	s := NewServer(nil)
	_, err := s.CreateTeam(context.Background(), &teamv1.CreateTeamRequest{Name: "Team", OwnerId: ""})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}

func TestSetRole_RejectsInvalidRole(t *testing.T) {
	s := NewServer(nil)
	_, err := s.SetRole(context.Background(), &teamv1.SetRoleRequest{TeamId: "t1", UserId: "u1", Role: "superuser"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}
