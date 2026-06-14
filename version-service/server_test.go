package main

import (
	"testing"

	"github.com/koz/filevault/internal/textdiff"
)

func TestDiff_AddedLines(t *testing.T) {
	binary, _, added, removed := textdiff.Diff([]byte("a\nb"), []byte("a\nb\nc"))
	if binary {
		t.Fatal("text input must not be flagged binary")
	}
	if added != 1 || removed != 0 {
		t.Errorf("added=%d removed=%d, want 1/0", added, removed)
	}
}

func TestDiff_RemovedLines(t *testing.T) {
	_, _, added, removed := textdiff.Diff([]byte("a\nb\nc"), []byte("a\nc"))
	if added != 0 || removed != 1 {
		t.Errorf("added=%d removed=%d, want 0/1", added, removed)
	}
}

func TestDiff_ModifiedLine(t *testing.T) {
	_, lines, added, removed := textdiff.Diff([]byte("hello\nworld"), []byte("hello\ngophers"))
	if added != 1 || removed != 1 {
		t.Errorf("added=%d removed=%d, want 1/1", added, removed)
	}
	// First line is unchanged context.
	if len(lines) == 0 || lines[0].Op != " " || lines[0].Text != "hello" {
		t.Errorf("expected first line to be unchanged context 'hello', got %+v", lines[0])
	}
}

func TestDiff_IdenticalNoChanges(t *testing.T) {
	_, _, added, removed := textdiff.Diff([]byte("same\ntext"), []byte("same\ntext"))
	if added != 0 || removed != 0 {
		t.Errorf("identical inputs should have no changes, got added=%d removed=%d", added, removed)
	}
}

func TestDiff_BinaryDetected(t *testing.T) {
	binary, _, _, _ := textdiff.Diff([]byte{0x00, 0x01, 0x02}, []byte("text"))
	if !binary {
		t.Error("content with NUL bytes should be detected as binary")
	}
}
