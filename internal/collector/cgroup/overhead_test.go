package cgroup

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestFixtureScrapeOverheadAndChurn(t *testing.T) {
	root := t.TempDir()
	id := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	uid := "4a2cd79c-1322-4314-a6d9-13bbe84c27b9"
	makeCG := func(name string) string {
		p := filepath.Join(root, "kubepods/burstable/pod"+uid+"/"+name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(p, "cpu.stat"), []byte("usage_usec 1000\nnr_periods 2\nnr_throttled 0\nthrottled_usec 0\n"), 0o644)
		_ = os.WriteFile(filepath.Join(p, "memory.current"), []byte("4096\n"), 0o644)
		_ = os.WriteFile(filepath.Join(p, "memory.stat"), []byte("anon 100\ninactive_file 0\n"), 0o644)
		return p
	}
	makeCG(id)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()
	const n = 50
	for i := 0; i < n; i++ {
		found, err := Discover(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, cg := range found {
			if _, err := ReadSnapshot(cg.Path); err != nil {
				t.Fatal(err)
			}
		}
		if i == 10 {
			_ = os.RemoveAll(filepath.Join(root, "kubepods/burstable/pod"+uid+"/"+id))
			makeCG("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
		}
	}
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	t.Logf("fixture scrapes=%d duration=%s heap_delta=%d pause_ns=%d", n, elapsed, int64(after.HeapAlloc)-int64(before.HeapAlloc), after.PauseTotalNs-before.PauseTotalNs)
	if elapsed > 5*time.Second {
		t.Fatalf("fixture scrape loop too slow: %s", elapsed)
	}
}
