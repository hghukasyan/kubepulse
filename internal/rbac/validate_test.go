package rbac

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultRBAC(t *testing.T) {
	root := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(root, "deploy/kubernetes/rbac.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDefaultProfile(DefaultManifests(root)...); err != nil {
		t.Fatal(err)
	}
}

func TestAgentTelemetryRoleHasNoForbiddenVerbs(t *testing.T) {
	root := filepath.Join("..", "..")
	b, err := os.ReadFile(filepath.Join(root, "deploy/helm/kubepulse/templates/rbac-telemetry.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ToLower(string(b))
	for _, bad := range []string{"nodes/proxy", "pods/exec", "secrets", "pods/attach", "deployments", "\"list\"", "\"patch\"", "\"delete\""} {
		if strings.Contains(text, bad) {
			t.Fatalf("telemetry role contains %s", bad)
		}
	}
}

func TestAgentCannotMutateWorkloads(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, name := range []string{
		"deploy/helm/kubepulse/templates/rbac-agent.yaml",
		"deploy/helm/kubepulse/templates/rbac-telemetry.yaml",
	} {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ToLower(string(b))
		for _, bad := range []string{"deployments", "replicasets", "pods/exec", "secrets", "nodes/proxy"} {
			if strings.Contains(text, bad) {
				t.Fatalf("%s grants %s", name, bad)
			}
		}
	}
}

func TestDetectsProxy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rbac.yaml")
	if err := os.WriteFile(path, []byte("resources: [\"nodes/proxy\"]\nverbs: [\"get\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDefaultProfile(path); err == nil {
		t.Fatal("expected proxy permission to fail validation")
	}
}
