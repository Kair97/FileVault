package main

import (
	"context"
	"testing"

	filev1 "github.com/koz/filevault/gen/file/v1"
	"github.com/koz/filevault/internal/blobstore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestUpload_RejectsEmptyContent(t *testing.T) {
	s := NewServer(nil, nil) // validation happens before DB/blob access
	_, err := s.UploadFile(context.Background(), &filev1.UploadFileRequest{
		UserId: "u1", Name: "x.txt", Content: nil,
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}

func TestUpload_RejectsEmptyUser(t *testing.T) {
	s := NewServer(nil, nil)
	_, err := s.UploadFile(context.Background(), &filev1.UploadFileRequest{
		UserId: "", Name: "x.txt", Content: []byte("hi"),
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}

func TestBlobstore_Deduplicates(t *testing.T) {
	store, err := blobstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("the same bytes")

	p1, dedup1, err := store.Put(content)
	if err != nil {
		t.Fatal(err)
	}
	if dedup1 {
		t.Error("first write should not be a dedup hit")
	}

	p2, dedup2, err := store.Put(content)
	if err != nil {
		t.Fatal(err)
	}
	if !dedup2 {
		t.Error("second identical write should be a dedup hit")
	}
	if p1 != p2 {
		t.Errorf("identical content must map to the same path: %q vs %q", p1, p2)
	}

	got, err := store.Get(p1)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Errorf("round-trip mismatch: %q", got)
	}
}

func TestBlobstore_DifferentContentDifferentPath(t *testing.T) {
	store, _ := blobstore.New(t.TempDir())
	a, _, _ := store.Put([]byte("alpha"))
	b, _, _ := store.Put([]byte("beta"))
	if a == b {
		t.Error("different content must not collide on the same path")
	}
}
