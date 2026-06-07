package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeCorrupt(dir string) error {
	return os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{"), 0o644)
}

func TestChecksumMismatch(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(DefaultConfig(dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "n_u_c.json"), []byte(`{"checksum":"00","payload":{"schemaVersion":1}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.LoadWindow(time.Hour, time.Now()); err == nil {
		t.Fatal("expected checksum failure")
	}
}
