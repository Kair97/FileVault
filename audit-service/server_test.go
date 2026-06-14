package main

import (
	"context"
	"testing"

	auditv1 "github.com/koz/filevault/gen/audit/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestLogAction_RejectsMissingAction(t *testing.T) {
	s := NewServer(nil) // validation runs before DB access
	_, err := s.LogAction(context.Background(), &auditv1.LogActionRequest{
		Action: "", ResourceType: "file",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}

func TestLogAction_RejectsMissingResourceType(t *testing.T) {
	s := NewServer(nil)
	_, err := s.LogAction(context.Background(), &auditv1.LogActionRequest{
		Action: "upload", ResourceType: "",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}

func TestGetUserActivity_RejectsMissingUser(t *testing.T) {
	s := NewServer(nil)
	_, err := s.GetUserActivity(context.Background(), &auditv1.GetUserActivityRequest{UserId: ""})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}
