package model

// SchedulingInventory is optional cluster-state required for consolidation simulation.
// Older snapshots omit these fields; the optimizer then treats scheduling data as incomplete.
type SchedulingInventory struct {
	Complete bool              `json:"complete"`
	Notes    []string          `json:"notes,omitempty"`
	PDBs     []PDBInventory    `json:"pdbs,omitempty"`
	Volumes  []VolumeInventory `json:"volumes,omitempty"`
}

type Taint struct {
	Key    string `json:"key"`
	Value  string `json:"value,omitempty"`
	Effect string `json:"effect"`
}

type Toleration struct {
	Key               string `json:"key,omitempty"`
	Operator          string `json:"operator,omitempty"`
	Value             string `json:"value,omitempty"`
	Effect            string `json:"effect,omitempty"`
	TolerationSeconds *int64 `json:"tolerationSeconds,omitempty"`
}

type LabelSelector struct {
	MatchLabels      map[string]string          `json:"matchLabels,omitempty"`
	MatchExpressions []LabelSelectorRequirement `json:"matchExpressions,omitempty"`
}

type LabelSelectorRequirement struct {
	Key      string   `json:"key"`
	Operator string   `json:"operator"`
	Values   []string `json:"values,omitempty"`
}

type NodeSelectorTerm struct {
	MatchExpressions []LabelSelectorRequirement `json:"matchExpressions,omitempty"`
	MatchFields      []LabelSelectorRequirement `json:"matchFields,omitempty"`
}

type NodeAffinity struct {
	Required  []NodeSelectorTerm `json:"required,omitempty"`
	Preferred bool               `json:"preferred,omitempty"`
}

type PodAffinityTerm struct {
	LabelSelector *LabelSelector `json:"labelSelector,omitempty"`
	Namespaces    []string       `json:"namespaces,omitempty"`
	TopologyKey   string         `json:"topologyKey"`
}

type PodAffinity struct {
	Required     []PodAffinityTerm `json:"required,omitempty"`
	AntiRequired []PodAffinityTerm `json:"antiRequired,omitempty"`
	Preferred    bool              `json:"preferred,omitempty"`
}

type TopologySpread struct {
	MaxSkew           int            `json:"maxSkew"`
	TopologyKey       string         `json:"topologyKey"`
	WhenUnsatisfiable string         `json:"whenUnsatisfiable"`
	LabelSelector     *LabelSelector `json:"labelSelector,omitempty"`
	MinDomains        *int32         `json:"minDomains,omitempty"`
}

type HostPort struct {
	Protocol string `json:"protocol,omitempty"`
	Port     int32  `json:"port"`
	HostIP   string `json:"hostIP,omitempty"`
}

type VolumeRef struct {
	Name      string `json:"name"`
	ClaimName string `json:"claimName,omitempty"`
	HostPath  string `json:"hostPath,omitempty"`
	EmptyDir  bool   `json:"emptyDir,omitempty"`
}

type PDBInventory struct {
	Namespace         string            `json:"namespace"`
	Name              string            `json:"name"`
	Selector          *LabelSelector    `json:"selector,omitempty"`
	MinAvailable      *int32            `json:"minAvailable,omitempty"`
	MaxUnavailable    *int32            `json:"maxUnavailable,omitempty"`
	MinAvailablePct   string            `json:"minAvailablePercent,omitempty"`
	MaxUnavailablePct string            `json:"maxUnavailablePercent,omitempty"`
	Labels            map[string]string `json:"labels,omitempty"`
}

type VolumeInventory struct {
	ClaimNamespace string             `json:"claimNamespace,omitempty"`
	ClaimName      string             `json:"claimName,omitempty"`
	VolumeName     string             `json:"volumeName,omitempty"`
	StorageClass   string             `json:"storageClass,omitempty"`
	Local          bool               `json:"local,omitempty"`
	HostPath       bool               `json:"hostPath,omitempty"`
	NodeAffinity   []NodeSelectorTerm `json:"nodeAffinity,omitempty"`
	CapacityBytes  int64              `json:"capacityBytes,omitempty"`
}
