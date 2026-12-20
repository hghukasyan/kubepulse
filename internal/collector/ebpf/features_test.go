package ebpf

import (
	"runtime"
	"testing"
)

func TestDetectFeaturesDoesNotClaimUnsupportedPass(t *testing.T) {
	f := DetectFeatures()
	if runtime.GOOS != "linux" {
		if f.Supported {
			t.Fatal("non-linux must not report eBPF supported")
		}
		if f.Detail == "" {
			t.Fatal("missing detail")
		}
		return
	}
	if !f.BTF && f.Supported {
		t.Fatal("missing BTF cannot be supported")
	}
}
