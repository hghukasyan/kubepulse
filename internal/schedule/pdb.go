package schedule

import (
	"strconv"
	"strings"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func PDBBlocks(c Cluster, moving []Pod) []string {
	return PDBBlocksAssigned(c, moving, nil)
}

func PDBBlocksAssigned(c Cluster, moving []Pod, assigned map[string]string) []string {
	if !c.Complete && len(c.PDBs) == 0 {
		return []string{"pod disruption budgets are unknown"}
	}
	if len(c.PDBs) == 0 {
		return nil
	}
	movingKeys := map[string]struct{}{}
	for _, p := range moving {
		movingKeys[p.Key] = struct{}{}
	}
	var reasons []string
	for _, pdb := range c.PDBs {
		var matched []Pod
		for _, p := range c.Pods {
			if p.Namespace != pdb.Namespace {
				continue
			}
			if assigned != nil {
				if node := assigned[p.Key]; node != "" {
					p.NodeName = node
				}
			}
			if MatchSelector(p.Labels, pdb.Selector) {
				matched = append(matched, p)
			}
		}
		if len(matched) == 0 {
			continue
		}
		disrupt := 0
		for _, p := range matched {
			if _, ok := movingKeys[p.Key]; ok {
				disrupt++
			}
		}
		if disrupt == 0 {
			continue
		}
		allowed := allowedDisruptions(pdb, len(matched))
		if disrupt > allowed {
			reasons = append(reasons, "pod disruption budget "+pdb.Namespace+"/"+pdb.Name+" would be violated")
		}
	}
	return reasons
}

func allowedDisruptions(pdb model.PDBInventory, total int) int {
	if pdb.MaxUnavailable != nil {
		return int(*pdb.MaxUnavailable)
	}
	if pdb.MaxUnavailablePct != "" {
		return percentOf(pdb.MaxUnavailablePct, total)
	}
	min := 0
	if pdb.MinAvailable != nil {
		min = int(*pdb.MinAvailable)
	}
	if pdb.MinAvailablePct != "" {
		min = percentOf(pdb.MinAvailablePct, total)
	}
	allowed := total - min
	if allowed < 0 {
		return 0
	}
	return allowed
}

func percentOf(raw string, total int) int {
	raw = strings.TrimSpace(strings.TrimSuffix(raw, "%"))
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return total * n / 100
}
