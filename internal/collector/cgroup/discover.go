package cgroup

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	containerdScope = regexp.MustCompile(`cri-containerd-([0-9a-f]{64})\.scope$`)
	crioScope       = regexp.MustCompile(`crio-([0-9a-f]{64})\.scope$`)
	dockerScope     = regexp.MustCompile(`(?:docker-|cri-dockerd-)([0-9a-f]{64})\.scope$`)
	podUIDsystemd   = regexp.MustCompile(`pod([0-9a-f]{8}_[0-9a-f]{4}_[0-9a-f]{4}_[0-9a-f]{4}_[0-9a-f]{12})`)
	podUIDcgroupfs  = regexp.MustCompile(`pod([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)
	podUIDCompact   = regexp.MustCompile(`pod([0-9a-f]{32})`)
	hex64           = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type ContainerCgroup struct {
	Path        string
	ContainerID string
	PodUID      string
}

func DefaultRoot() string {
	return "/sys/fs/cgroup"
}

func Available(root string) bool {
	_, err := os.Stat(filepath.Join(root, "cgroup.controllers"))
	return err == nil
}

func Discover(root string) ([]ContainerCgroup, error) {
	if root == "" {
		root = DefaultRoot()
	}
	var out []ContainerCgroup
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		id, ok := ContainerIDFromPath(path)
		if !ok {
			return nil
		}
		if _, err := os.Stat(filepath.Join(path, "cpu.stat")); err != nil {
			return nil
		}
		out = append(out, ContainerCgroup{
			Path:        path,
			ContainerID: id,
			PodUID:      PodUIDFromPath(path),
		})
		return nil
	})
	return out, err
}

func ContainerIDFromPath(path string) (string, bool) {
	base := filepath.Base(path)
	for _, re := range []*regexp.Regexp{containerdScope, crioScope, dockerScope} {
		if m := re.FindStringSubmatch(base); len(m) == 2 {
			return m[1], true
		}
	}
	if hex64.MatchString(base) && PodUIDFromPath(path) != "" {
		return base, true
	}
	return "", false
}

func PodUIDFromPath(path string) string {
	if m := podUIDsystemd.FindStringSubmatch(path); len(m) == 2 {
		return strings.ReplaceAll(m[1], "_", "-")
	}
	if m := podUIDcgroupfs.FindStringSubmatch(path); len(m) == 2 {
		return m[1]
	}
	if m := podUIDCompact.FindStringSubmatch(path); len(m) == 2 {
		return formatUID(m[1])
	}
	return ""
}

func formatUID(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "_", ""), "-", "")
	if len(s) != 32 {
		return s
	}
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:32]
}

func NormalizeContainerID(id string) string {
	id = strings.TrimSpace(id)
	if i := strings.Index(id, "://"); i >= 0 {
		id = id[i+3:]
	}
	return id
}
