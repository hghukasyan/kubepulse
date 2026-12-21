package optimization

import (
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/internal/schedule"
)

func costView(cluster schedule.Cluster, plan Plan, prices *pricing.File) CostView {
	view := CostView{
		RealizedHourlySavings: 0,
		Notes: []string{
			"realized financial savings are never claimed by simulation",
			"reservation reduction is not the same as removable infrastructure",
		},
	}
	if prices != nil {
		view.Currency = prices.Currency
	} else {
		view.Notes = append(view.Notes, "no pricing file was provided; financial estimates are omitted")
	}
	state := schedule.NewState(cluster, plan.Headroom)
	for _, n := range cluster.Nodes {
		remain := state.Remaining(n)
		if remain.CPUMillis > 0 {
			view.ReclaimableCPUMillis += remain.CPUMillis
		}
		if remain.MemoryBytes > 0 {
			view.ReclaimableMemoryBytes += remain.MemoryBytes
		}
		view.ReservationReductionCPUMillis += n.Allocatable.CPUMillis - state.Used[n.Name].CPUMillis
		view.ReservationReductionMemory += n.Allocatable.MemoryBytes - state.Used[n.Name].MemoryBytes
	}
	view.RemovableNodes = append([]string{}, plan.RemovableNodes...)
	for _, name := range plan.RemovableNodes {
		if n, ok := findNode(cluster, name); ok {
			view.RemovableCPUMillis += n.Allocatable.CPUMillis
			view.RemovableMemoryBytes += n.Allocatable.MemoryBytes
		}
	}
	if prices == nil {
		return view
	}
	var hourly float64
	priced := true
	for _, name := range plan.RemovableNodes {
		h, ok, note := nodeHourly(name, cluster, prices)
		if note != "" {
			view.Notes = append(view.Notes, note)
		}
		if !ok {
			priced = false
			continue
		}
		hourly += h
	}
	if priced && len(plan.RemovableNodes) > 0 {
		view.EstimatedHourlySavings = &hourly
		monthly := hourly * 730
		view.EstimatedMonthlySavings = &monthly
	}
	return view
}

func nodeHourly(name string, cluster schedule.Cluster, prices *pricing.File) (float64, bool, string) {
	if prices == nil {
		return 0, false, ""
	}
	if np, ok := prices.NodePlans[name]; ok {
		return planHourly(name, np)
	}
	node, _ := findNode(cluster, name)
	if node.Labels != nil {
		if it := node.Labels["node.kubernetes.io/instance-type"]; it != "" {
			if np, ok := prices.InstanceTypes[it]; ok {
				return planHourly(name, np)
			}
		}
	}
	rate := prices.Default
	if r, ok := prices.Nodes[name]; ok {
		rate = &r
	}
	if rate == nil {
		return 0, false, "no price for node " + name
	}
	return pricing.Hourly(*rate, node.Allocatable.CPUMillis, node.Allocatable.MemoryBytes), true, ""
}

func planHourly(name string, np pricing.NodePlan) (float64, bool, string) {
	billing := np.Billing
	if billing == "" {
		billing = "hourly"
	}
	switch billing {
	case "prepaid":
		return 0, true, "node " + name + " is prepaid; deleting it does not immediately save money"
	case "monthly", "dedicated":
		if np.Monthly != nil {
			return *np.Monthly / 730, np.Removable == nil || *np.Removable, "node " + name + " uses " + billing + " billing; savings apply only if the plan can actually be cancelled"
		}
	case "spot":
		if np.Hourly != nil {
			return *np.Hourly, true, "node " + name + " is spot capacity; estimated savings are interruptible"
		}
	}
	if np.Hourly != nil {
		return *np.Hourly, np.Removable == nil || *np.Removable, ""
	}
	if np.Monthly != nil {
		return *np.Monthly / 730, true, ""
	}
	return 0, false, "node " + name + " has no usable price"
}

func nodePrices(cluster schedule.Cluster, prices *pricing.File) map[string]float64 {
	out := map[string]float64{}
	if prices == nil {
		return out
	}
	for _, n := range cluster.Nodes {
		if h, ok, _ := nodeHourly(n.Name, cluster, prices); ok {
			out[n.Name] = h
		}
	}
	return out
}
