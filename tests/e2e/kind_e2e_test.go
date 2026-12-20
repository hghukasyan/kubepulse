package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDisposableClusterGuards(t *testing.T) {
	if os.Getenv("KUBEPULSE_E2E_AUTHORIZED") != "disposable" {
		t.Skip("set KUBEPULSE_E2E_AUTHORIZED=disposable with an isolated kubeconfig")
	}
	kubeconfig := os.Getenv("KUBEPULSE_E2E_KUBECONFIG")
	ctx := os.Getenv("KUBEPULSE_E2E_CONTEXT")
	if kubeconfig == "" || ctx == "" {
		t.Fatal("isolated kubeconfig and context are required")
	}
	home, _ := os.UserHomeDir()
	if filepath.Clean(kubeconfig) == filepath.Join(home, ".kube", "config") {
		t.Fatal("refusing default kubeconfig")
	}
	if strings.Contains(ctx, "gke_") || strings.Contains(ctx, "production") || strings.Contains(ctx, "k8s-lab") {
		t.Fatalf("refusing context %q", ctx)
	}
}
