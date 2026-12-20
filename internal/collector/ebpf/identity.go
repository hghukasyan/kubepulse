package ebpf

import (
	"os"
	"path/filepath"

	"github.com/kubepulse/kubepulse/pkg/model"
)

// ContainerIdentity is the userspace attribution target for one cgroup.
type ContainerIdentity struct {
	CgroupID    uint64
	Path        string
	PodUID      string
	ContainerID string
	RestartID   string
	ClusterID   string
	Node        string
	Sandbox     bool
}

// Index maps cgroup IDs to discovered containers. Unknown or ambiguous IDs stay unmatched.
type Index struct {
	byID      map[uint64]ContainerIdentity
	ambiguous map[uint64]struct{}
}

func NewIndex() *Index {
	return &Index{byID: map[uint64]ContainerIdentity{}, ambiguous: map[uint64]struct{}{}}
}

func (idx *Index) Add(id ContainerIdentity) {
	if idx == nil || id.CgroupID == 0 {
		return
	}
	if _, bad := idx.ambiguous[id.CgroupID]; bad {
		return
	}
	if prev, exists := idx.byID[id.CgroupID]; exists {
		if prev.ContainerID != id.ContainerID || prev.PodUID != id.PodUID {
			delete(idx.byID, id.CgroupID)
			idx.ambiguous[id.CgroupID] = struct{}{}
		}
		return
	}
	idx.byID[id.CgroupID] = id
}

func (idx *Index) Lookup(cgroupID uint64) (ContainerIdentity, bool) {
	if idx == nil || cgroupID == 0 {
		return ContainerIdentity{}, false
	}
	if _, bad := idx.ambiguous[cgroupID]; bad {
		return ContainerIdentity{}, false
	}
	id, ok := idx.byID[cgroupID]
	return id, ok
}

func (idx *Index) Ambiguous(cgroupID uint64) bool {
	if idx == nil {
		return false
	}
	_, ok := idx.ambiguous[cgroupID]
	return ok
}

func (idx *Index) AmbiguousCount() int {
	if idx == nil {
		return 0
	}
	return len(idx.ambiguous)
}

func (idx *Index) Len() int {
	if idx == nil {
		return 0
	}
	return len(idx.byID)
}

// MapDescendants records child cgroup IDs under a discovered container.
// Nested IDs inherit the parent container identity. Conflicting trees become unmatched.
func MapDescendants(idx *Index, parent ContainerIdentity) error {
	if idx == nil || parent.Path == "" || parent.CgroupID == 0 {
		return nil
	}
	idx.Add(parent)
	return filepath.WalkDir(parent.Path, func(path string, d os.DirEntry, err error) error {
		if err != nil || d == nil || !d.IsDir() || path == parent.Path {
			return nil
		}
		id, err := CgroupIDFromPath(path)
		if err != nil || id == 0 {
			return nil
		}
		child := parent
		child.Path = path
		child.CgroupID = id
		idx.Add(child)
		return nil
	})
}

// MergeCgroupTree combines scheduler histograms for a container cgroup and
// any nested child cgroups. Unknown IDs are ignored.
func MergeCgroupTree(path string, byCgroup map[uint64]model.SchedulerStats) (model.SchedulerStats, bool) {
	var merged *model.SchedulerStats
	add := func(p string) {
		id, err := CgroupIDFromPath(p)
		if err != nil {
			return
		}
		st, ok := byCgroup[id]
		if !ok {
			return
		}
		merged = model.MergeSchedulerStats(merged, &st)
	}
	add(path)
	_ = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil || d == nil || !d.IsDir() || p == path {
			return nil
		}
		add(p)
		return nil
	})
	if merged == nil {
		return model.SchedulerStats{}, false
	}
	return *merged, true
}
