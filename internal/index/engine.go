package index

import (
	"fmt"
	"sort"

	"github.com/kubepulse/kubepulse/internal/bits"
	"github.com/kubepulse/kubepulse/internal/schedule"
	"github.com/kubepulse/kubepulse/pkg/model"
)

type Strategy string

const (
	FirstFit Strategy = "ffd"
	BestFit  Strategy = "bfd"
	Cost     Strategy = "cost"
)

type Stats struct {
	FeasibleCalls   int64
	Rejected        int64
	NodeComparisons int64
	Candidates      int64
	CacheHits       int64
	CacheMisses     int64
}

type Engine struct {
	Cluster   schedule.Cluster
	Headroom  float64
	nodeOf    map[string]int
	podOf     map[string]int
	assigned  []int
	podsOn    [][]int
	Res       NodeResources
	usedCPU   []int64
	usedMem   []int64
	allocCPU  []int64
	allocMem  []int64
	remainCPU []int64
	remainMem []int64
	extUsed   []map[string]int64
	extAlloc  []map[string]int64
	hostPorts []map[string]struct{}
	ignore    bits.Set
	ready     bits.Set
	unsched   bits.Set
	label     map[string]map[string]bits.Set
	arch      map[string]bits.Set
	zone      map[string]bits.Set
	noTaint   bits.Set
	volumes   map[string]model.VolumeInventory
	static    []bits.Set
	staticOK  []bool
	hasDyn    bool
	scratch   bits.Set
	work      bits.Set
	prices    []float64
	assignedN map[string]string
	baseMask  bits.Set
	baseOK    bool
	nameRank  []int
	keep      bits.Set
	capMask   bits.Set
	scoreOrd  []int
	scorePos  []int
	scoreCPU  int64
	scoreMem  int64
	scoreCost bool
	scoreOK   bool
	Stats     Stats
}

type delta struct {
	pod  int
	from int
	to   int
}

func New(cluster schedule.Cluster, headroom float64) *Engine {
	cluster.Pods = append([]schedule.Pod{}, cluster.Pods...)
	cluster.Nodes = append([]schedule.Node{}, cluster.Nodes...)
	e := &Engine{
		Cluster:   cluster,
		Headroom:  headroom,
		nodeOf:    map[string]int{},
		podOf:     map[string]int{},
		label:     map[string]map[string]bits.Set{},
		arch:      map[string]bits.Set{},
		zone:      map[string]bits.Set{},
		volumes:   map[string]model.VolumeInventory{},
		assignedN: map[string]string{},
	}
	n := len(cluster.Nodes)
	e.assigned = make([]int, len(cluster.Pods))
	e.podsOn = make([][]int, n)
	e.Res = NodeResources{CPU: make([]int64, n), Memory: make([]int64, n), Headroom: make([]int64, n)}
	e.usedCPU = make([]int64, n)
	e.usedMem = make([]int64, n)
	e.allocCPU = make([]int64, n)
	e.allocMem = make([]int64, n)
	e.remainCPU = make([]int64, n)
	e.remainMem = make([]int64, n)
	e.extUsed = make([]map[string]int64, n)
	e.extAlloc = make([]map[string]int64, n)
	e.hostPorts = make([]map[string]struct{}, n)
	e.ignore = bits.New(n)
	e.ready = bits.New(n)
	e.unsched = bits.New(n)
	e.noTaint = bits.New(n)
	e.scratch = bits.New(n)
	e.work = bits.New(n)
	e.baseMask = bits.New(n)
	e.keep = bits.New(n)
	e.capMask = bits.New(n)
	e.scoreOrd = make([]int, n)
	e.scorePos = make([]int, n)
	e.static = make([]bits.Set, len(cluster.Pods))
	e.staticOK = make([]bool, len(cluster.Pods))
	e.prices = make([]float64, n)
	e.nameRank = make([]int, n)
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool { return cluster.Nodes[order[i]].Name < cluster.Nodes[order[j]].Name })
	for rank, id := range order {
		e.nameRank[id] = rank
	}
	for i, node := range cluster.Nodes {
		e.nodeOf[node.Name] = i
		e.allocCPU[i] = node.Allocatable.CPUMillis
		e.allocMem[i] = node.Allocatable.MemoryBytes
		fitCPU := applyHeadroom(node.Allocatable.CPUMillis, headroom)
		fitMem := applyHeadroom(node.Allocatable.MemoryBytes, headroom)
		e.Res.CPU[i] = fitCPU
		e.Res.Memory[i] = fitMem
		e.Res.Headroom[i] = node.Allocatable.CPUMillis - fitCPU
		e.remainCPU[i] = fitCPU
		e.remainMem[i] = fitMem
		e.extAlloc[i] = copyMap(node.Allocatable.Extended)
		e.extUsed[i] = map[string]int64{}
		e.hostPorts[i] = map[string]struct{}{}
		if node.Ready {
			e.ready.SetBit(i)
		}
		if node.Unschedulable {
			e.unsched.SetBit(i)
		}
		if !hasBlockingTaint(node) {
			e.noTaint.SetBit(i)
		}
		e.addLabelIndex(i, node)
		if node.Arch != "" {
			e.addIndex(e.arch, node.Arch, i, n)
		}
		if node.Zone != "" {
			e.addIndex(e.zone, node.Zone, i, n)
		}
	}
	for i, p := range cluster.Pods {
		e.podOf[p.Key] = i
		e.assigned[i] = -1
		if p.Affinity != nil || len(p.Spread) > 0 || len(p.Volumes) > 0 || len(p.HostPorts) > 0 || len(p.Request.Extended) > 0 || len(p.Unsupported) > 0 {
			e.hasDyn = true
		}
	}
	for _, v := range cluster.Volumes {
		e.volumes[v.ClaimNamespace+"/"+v.ClaimName] = v
		e.hasDyn = true
	}
	for i, p := range cluster.Pods {
		if p.NodeName == "" {
			continue
		}
		if id, ok := e.nodeOf[p.NodeName]; ok {
			e.place(i, id)
		}
	}
	return e
}

func (e *Engine) addLabelIndex(id int, node schedule.Node) {
	n := len(e.Cluster.Nodes)
	for k, v := range node.Labels {
		if e.label[k] == nil {
			e.label[k] = map[string]bits.Set{}
		}
		if e.label[k][v] == nil {
			e.label[k][v] = bits.New(n)
		}
		e.label[k][v].SetBit(id)
	}
}

func (e *Engine) addIndex(dst map[string]bits.Set, key string, id, n int) {
	if dst[key] == nil {
		dst[key] = bits.New(n)
	}
	dst[key].SetBit(id)
}

func (e *Engine) NodeID(name string) (int, bool) {
	id, ok := e.nodeOf[name]
	return id, ok
}

func (e *Engine) PodID(key string) (int, bool) {
	id, ok := e.podOf[key]
	return id, ok
}

func (e *Engine) AssignedName(podKey string) string {
	id, ok := e.podOf[podKey]
	if !ok || e.assigned[id] < 0 {
		return ""
	}
	return e.Cluster.Nodes[e.assigned[id]].Name
}

func (e *Engine) PodIDsOn(nodeID int) []int {
	if nodeID < 0 || nodeID >= len(e.podsOn) {
		return nil
	}
	return e.podsOn[nodeID]
}

func (e *Engine) AssignedMap() map[string]string {
	for k := range e.assignedN {
		delete(e.assignedN, k)
	}
	for i, p := range e.Cluster.Pods {
		if e.assigned[i] >= 0 {
			e.assignedN[p.Key] = e.Cluster.Nodes[e.assigned[i]].Name
		}
	}
	return e.assignedN
}

func (e *Engine) UsedCPU(node string) int64 {
	id, ok := e.nodeOf[node]
	if !ok {
		return 0
	}
	return e.usedCPU[id]
}

func (e *Engine) UsedMem(node string) int64 {
	id, ok := e.nodeOf[node]
	if !ok {
		return 0
	}
	return e.usedMem[id]
}

func (e *Engine) SetIgnore(names []string) {
	e.ignore.ClearAll()
	for _, name := range names {
		if id, ok := e.nodeOf[name]; ok {
			e.ignore.SetBit(id)
		}
	}
	e.baseOK = false
	e.invalidateStatic()
}

func (e *Engine) IgnoreBitset() bits.Set { return e.ignore.Clone() }

func (e *Engine) RestoreIgnore(mask bits.Set) {
	e.ignore.CopyFrom(mask)
	e.baseOK = false
	e.invalidateStatic()
}

func (e *Engine) invalidateStatic() {
	for i := range e.staticOK {
		e.staticOK[i] = false
	}
}

func (e *Engine) place(podID, nodeID int) {
	p := e.Cluster.Pods[podID]
	e.assigned[podID] = nodeID
	e.podsOn[nodeID] = append(e.podsOn[nodeID], podID)
	e.usedCPU[nodeID] += p.Request.CPUMillis
	e.usedMem[nodeID] += p.Request.MemoryBytes
	e.remainCPU[nodeID] = e.Res.CPU[nodeID] - e.usedCPU[nodeID]
	e.remainMem[nodeID] = e.Res.Memory[nodeID] - e.usedMem[nodeID]
	for k, v := range p.Request.Extended {
		e.extUsed[nodeID][k] += v
	}
	for _, hp := range p.HostPorts {
		e.hostPorts[nodeID][hostPortKey(hp)] = struct{}{}
	}
	e.repositionScore(nodeID)
}

func (e *Engine) unplace(podID int) {
	nodeID := e.assigned[podID]
	if nodeID < 0 {
		return
	}
	p := e.Cluster.Pods[podID]
	e.assigned[podID] = -1
	e.removePodOn(nodeID, podID)
	e.usedCPU[nodeID] -= p.Request.CPUMillis
	e.usedMem[nodeID] -= p.Request.MemoryBytes
	e.remainCPU[nodeID] = e.Res.CPU[nodeID] - e.usedCPU[nodeID]
	e.remainMem[nodeID] = e.Res.Memory[nodeID] - e.usedMem[nodeID]
	for k, v := range p.Request.Extended {
		e.extUsed[nodeID][k] -= v
	}
	for _, hp := range p.HostPorts {
		delete(e.hostPorts[nodeID], hostPortKey(hp))
	}
	e.repositionScore(nodeID)
}

func (e *Engine) PlacePod(key, node string) {
	podID, ok1 := e.podOf[key]
	nodeID, ok2 := e.nodeOf[node]
	if ok1 && ok2 {
		if e.assigned[podID] >= 0 {
			e.unplace(podID)
		}
		e.place(podID, nodeID)
	}
}

func (e *Engine) UnplacePod(key string) {
	if id, ok := e.podOf[key]; ok {
		e.unplace(id)
	}
}

func (e *Engine) Fits(podID, nodeID int) bool {
	p := e.Cluster.Pods[podID]
	if p.Request.CPUMillis > e.remainCPU[nodeID] || p.Request.MemoryBytes > e.remainMem[nodeID] {
		return false
	}
	for name, need := range p.Request.Extended {
		if need > e.extAlloc[nodeID][name]-e.extUsed[nodeID][name] {
			return false
		}
	}
	return true
}

func (e *Engine) removePodOn(nodeID, podID int) {
	on := e.podsOn[nodeID]
	for i, id := range on {
		if id == podID {
			on[i] = on[len(on)-1]
			e.podsOn[nodeID] = on[:len(on)-1]
			return
		}
	}
}

func hostPortKey(hp model.HostPort) string {
	proto := hp.Protocol
	if proto == "" {
		proto = "TCP"
	}
	return fmt.Sprintf("%s/%d/%s", proto, hp.Port, hp.HostIP)
}

func hasBlockingTaint(node schedule.Node) bool {
	for _, taint := range node.Taints {
		if taint.Effect == "NoSchedule" || taint.Effect == "NoExecute" {
			return true
		}
	}
	return false
}

func copyMap(in map[string]int64) map[string]int64 {
	if len(in) == 0 {
		return map[string]int64{}
	}
	out := make(map[string]int64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (e *Engine) SetPrices(prices map[string]float64) {
	for i, n := range e.Cluster.Nodes {
		e.prices[i] = prices[n.Name]
	}
	e.scoreOK = false
}

func sortPods(pods []schedule.Pod) []schedule.Pod {
	ordered := append([]schedule.Pod{}, pods...)
	sort.SliceStable(ordered, func(i, j int) bool {
		si := ordered[i].Request.CPUMillis*1_000_000 + ordered[i].Request.MemoryBytes/1024
		sj := ordered[j].Request.CPUMillis*1_000_000 + ordered[j].Request.MemoryBytes/1024
		if si != sj {
			return si > sj
		}
		return ordered[i].Key < ordered[j].Key
	})
	return ordered
}
