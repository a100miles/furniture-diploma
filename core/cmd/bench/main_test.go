package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/bench"
)

func TestGenerateWritesTheCommittedRooms(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rooms.json")
	var log bytes.Buffer
	if err := run([]string{"-generate", "-rooms", path}, &log); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../../../spec/benchmark/rooms.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("go run ./cmd/bench -generate does not reproduce spec/benchmark/rooms.json")
	}
}

func TestParseMethods(t *testing.T) {
	ms, err := parseMethods("joint, seq_quality")
	if err != nil || len(ms) != 2 || ms[0] != bench.Joint || ms[1] != bench.SeqQuality {
		t.Errorf("got %v, %v", ms, err)
	}
	if ms, err := parseMethods(""); err != nil || ms != nil {
		t.Errorf("empty list: %v, %v", ms, err)
	}
	if _, err := parseMethods("joint,nonsense"); err == nil {
		t.Error("an unknown method must be an error")
	}
}

func TestBadFlags(t *testing.T) {
	var log bytes.Buffer
	if err := run([]string{"-only", "x"}, &log); err == nil {
		t.Error("an unknown method must fail")
	}
	if err := run([]string{"-nonsense"}, &log); err == nil {
		t.Error("an unknown flag must fail")
	}
	if err := run([]string{"-rooms", "/nonexistent/rooms.json"}, &log); err == nil {
		t.Error("a missing rooms file must fail")
	}
}
