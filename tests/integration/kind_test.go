package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuthorizedDisposableEnvironment(t *testing.T) {
	if os.Getenv("KUBEPULSE_TEST_AUTHORIZED") != "disposable" {
		t.Skip("set KUBEPULSE_TEST_AUTHORIZED=disposable with an isolated kubeconfig")
	}
	kubeconfig := os.Getenv("KUBEPULSE_TEST_KUBECONFIG")
	ctx := os.Getenv("KUBEPULSE_TEST_CONTEXT")
	if kubeconfig == "" || ctx == "" {
		t.Fatal("isolated kubeconfig and context are required")
	}
	home, _ := os.UserHomeDir()
	if filepath.Clean(kubeconfig) == filepath.Join(home, ".kube", "config") {
		t.Fatal("refusing default kubeconfig; use an isolated disposable kubeconfig")
	}
	if strings.Contains(ctx, "gke_") || strings.Contains(ctx, "production") || strings.Contains(ctx, "k8s-lab") {
		t.Fatalf("refusing context %q", ctx)
	}
}
