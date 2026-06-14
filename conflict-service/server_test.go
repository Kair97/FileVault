package main

import (
	"context"
	"testing"

	conflictv1 "github.com/koz/filevault/gen/conflict/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestEvaluateConflict_NoConflict(t *testing.T) {
	conflict, blocker, _ := evaluateConflict(3, 3, "", "user-1")
	if conflict {
		t.Error("base equal to latest with no lock must not conflict")
	}
	if blocker != "" {
		t.Errorf("expected no lock blocker, got %q", blocker)
	}
}

func TestEvaluateConflict_StaleBase(t *testing.T) {
	conflict, _, reason := evaluateConflict(5, 3, "", "user-1")
	if !conflict {
		t.Error("editing an outdated base version must conflict")
	}
	if reason == "" {
		t.Error("expected a reason for the conflict")
	}
}

func TestEvaluateConflict_LockedByOther(t *testing.T) {
	conflict, blocker, _ := evaluateConflict(3, 3, "user-2", "user-1")
	if !conflict {
		t.Error("a foreign lock must produce a conflict")
	}
	if blocker != "user-2" {
		t.Errorf("blocker = %q, want user-2", blocker)
	}
}

func TestEvaluateConflict_OwnLockIsFine(t *testing.T) {
	conflict, _, _ := evaluateConflict(3, 3, "user-1", "user-1")
	if conflict {
		t.Error("holding your own lock should not be a conflict")
	}
}

func TestLockFile_RejectsEmptyUser(t *testing.T) {
	s := NewServer(nil)
	_, err := s.LockFile(context.Background(), &conflictv1.LockFileRequest{FileId: "f1", UserId: ""})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}
