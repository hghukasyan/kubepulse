package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "snap.json")
	in := &model.Snapshot{SchemaVersion: 1, CollectedAt: time.Unix(0, 0).UTC(), Demo: true}
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Demo {
		t.Fatal("expected demo")
	}
	if err := os.WriteFile(path, []byte(`{"checksum":"deadbeef","payload":{"schemaVersion":2,"demo":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected checksum mismatch")
	}
}
