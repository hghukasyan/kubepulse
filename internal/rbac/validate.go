package rbac

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var forbidden = []string{
	"nodes/proxy",
	"pods/exec",
	"pods/attach",
	"pods/portforward",
	"secrets",
	"\"*\"",
}

var mutating = []string{"create", "update", "patch", "delete", "deletecollection"}

func ValidateDefaultProfile(paths ...string) error {
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := strings.ToLower(string(b))
		for _, f := range forbidden {
			if strings.Contains(text, f) {
				return fmt.Errorf("%s grants forbidden permission %s", path, f)
			}
		}
		for _, v := range mutating {
			if strings.Contains(text, "\""+v+"\"") || strings.Contains(text, "- "+v) {
				return fmt.Errorf("%s grants mutating verb %s", path, v)
			}
		}
	}
	return nil
}

func DefaultManifests(root string) []string {
	return []string{
		filepath.Join(root, "deploy/kubernetes/rbac.yaml"),
		filepath.Join(root, "deploy/helm/kubepulse/templates/rbac.yaml"),
		filepath.Join(root, "deploy/helm/kubepulse/templates/rbac-agent.yaml"),
	}
}
