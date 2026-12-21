package model

import "time"

// SchemaVersion is defined in telemetry.go. Snapshot schema 1 remains readable.

type ResourceName string

const (
	ResourceCPU    ResourceName = "cpu"
	ResourceMemory ResourceName = "memory"
)

// Quantity is a canonical integer representation.
// CPU is millicores. Memory is bytes.
type Quantity struct {
	MilliValue int64 `json:"milliValue"`
}

type ResourceValues struct {
	CPUMillis   *int64 `json:"cpuMillis,omitempty"`
	MemoryBytes *int64 `json:"memoryBytes,omitempty"`
}

type ResourceRequirements struct {
	Requests ResourceValues `json:"requests"`
	Limits   ResourceValues `json:"limits"`
}

type ObjectRef struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	UID       string `json:"uid,omitempty"`
}

type ContainerSpec struct {
	Name      string               `json:"name"`
	Resources ResourceRequirements `json:"resources"`
	Sidecar   bool                 `json:"sidecar,omitempty"`
}

type ContainerStatus struct {
	Name         string `json:"name"`
	ContainerID  string `json:"containerID,omitempty"`
	RestartCount int32  `json:"restartCount"`
	Ready        bool   `json:"ready"`
	OOMKilled    bool   `json:"oomKilled"`
	LastReason   string `json:"lastReason,omitempty"`
}

type PodInventory struct {
	Ref        ObjectRef         `json:"ref"`
	NodeName   string            `json:"nodeName,omitempty"`
	Phase      string            `json:"phase"`
	QOSClass   string            `json:"qosClass,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
	Owners     []ObjectRef       `json:"owners,omitempty"`
	Workload   ObjectRef         `json:"workload"`
	Containers []ContainerSpec   `json:"containers"`
	Statuses   []ContainerStatus `json:"statuses"`
	StartTime  *time.Time        `json:"startTime,omitempty"`

	InitContainers   []ContainerSpec   `json:"initContainers,omitempty"`
	Overhead         ResourceValues    `json:"overhead,omitempty"`
	NodeSelector     map[string]string `json:"nodeSelector,omitempty"`
	Tolerations      []Toleration      `json:"tolerations,omitempty"`
	NodeAffinity     *NodeAffinity     `json:"nodeAffinity,omitempty"`
	PodAffinity      *PodAffinity      `json:"podAffinity,omitempty"`
	TopologySpread   []TopologySpread  `json:"topologySpread,omitempty"`
	HostPorts        []HostPort        `json:"hostPorts,omitempty"`
	Volumes          []VolumeRef       `json:"volumes,omitempty"`
	ExtendedRequests map[string]int64  `json:"extendedRequests,omitempty"`
	Priority         *int32            `json:"priority,omitempty"`
	DaemonSet        bool              `json:"daemonSet,omitempty"`
	SchedulerName    string            `json:"schedulerName,omitempty"`
	Unsupported      []string          `json:"unsupportedConstraints,omitempty"`
}

type NodeInventory struct {
	Name                string            `json:"name"`
	Labels              map[string]string `json:"labels,omitempty"`
	Allocatable         ResourceValues    `json:"allocatable"`
	Capacity            ResourceValues    `json:"capacity"`
	Ready               bool              `json:"ready"`
	Kernel              string            `json:"kernel,omitempty"`
	OSImage             string            `json:"osImage,omitempty"`
	Arch                string            `json:"arch,omitempty"`
	InternalIP          string            `json:"internalIP,omitempty"`
	Taints              []Taint           `json:"taints,omitempty"`
	Unschedulable       bool              `json:"unschedulable,omitempty"`
	Zone                string            `json:"zone,omitempty"`
	Region              string            `json:"region,omitempty"`
	ProviderID          string            `json:"providerID,omitempty"`
	ExtendedAllocatable map[string]int64  `json:"extendedAllocatable,omitempty"`
	LocalStorageBytes   *int64            `json:"localStorageBytes,omitempty"`
}

type WorkloadInventory struct {
	Ref        ObjectRef       `json:"ref"`
	Replicas   int32           `json:"replicas"`
	Ready      int32           `json:"ready"`
	Selector   string          `json:"selector,omitempty"`
	Containers []ContainerSpec `json:"containers"`
}

type PSISample struct {
	SomeAvg10  float64 `json:"someAvg10"`
	SomeAvg60  float64 `json:"someAvg60"`
	SomeAvg300 float64 `json:"someAvg300"`
	SomeTotal  uint64  `json:"someTotal"`
	FullAvg10  float64 `json:"fullAvg10"`
	FullAvg60  float64 `json:"fullAvg60"`
	FullAvg300 float64 `json:"fullAvg300"`
	FullTotal  uint64  `json:"fullTotal"`
}

type CPUStats struct {
	UsageUsec      *uint64  `json:"usageUsec,omitempty"`
	UserUsec       *uint64  `json:"userUsec,omitempty"`
	SystemUsec     *uint64  `json:"systemUsec,omitempty"`
	NrPeriods      *uint64  `json:"nrPeriods,omitempty"`
	NrThrottled    *uint64  `json:"nrThrottled,omitempty"`
	ThrottledUsec  *uint64  `json:"throttledUsec,omitempty"`
	UsageNanoCores *uint64  `json:"usageNanoCores,omitempty"`
	PeakMillicores *float64 `json:"peakMillicores,omitempty"`
}

type MemoryStats struct {
	CurrentBytes    *uint64 `json:"currentBytes,omitempty"`
	PeakBytes       *uint64 `json:"peakBytes,omitempty"`
	WorkingSetBytes *uint64 `json:"workingSetBytes,omitempty"`
	RSSBytes        *uint64 `json:"rssBytes,omitempty"`
	InactiveFile    *uint64 `json:"inactiveFile,omitempty"`
	OOMEvents       *uint64 `json:"oomEvents,omitempty"`
	OOMKillEvents   *uint64 `json:"oomKillEvents,omitempty"`
	MaxEvents       *uint64 `json:"maxEvents,omitempty"`
	FailCount       *uint64 `json:"failCount,omitempty"`
}

type MetricSource string

const (
	SourceCgroup   MetricSource = "cgroupv2"
	SourcePSI      MetricSource = "psi"
	SourceKubelet  MetricSource = "kubelet-summary"
	SourceCadvisor MetricSource = "cadvisor"
	SourceMetrics  MetricSource = "metrics.k8s.io"
	SourceFixture  MetricSource = "fixture"
	SourceDemo     MetricSource = "demo"
)

type ContainerSample struct {
	Timestamp    time.Time      `json:"timestamp"`
	Namespace    string         `json:"namespace"`
	Pod          string         `json:"pod"`
	PodUID       string         `json:"podUID,omitempty"`
	Container    string         `json:"container"`
	Node         string         `json:"node,omitempty"`
	RestartCount int32          `json:"restartCount"`
	ContainerID  string         `json:"containerID,omitempty"`
	RestartID    string         `json:"restartID,omitempty"`
	ClusterID    string         `json:"clusterID,omitempty"`
	CPU          CPUStats       `json:"cpu"`
	Memory       MemoryStats    `json:"memory"`
	CPUPSI       *PSISample     `json:"cpuPSI,omitempty"`
	MemoryPSI    *PSISample     `json:"memoryPSI,omitempty"`
	IOPSI        *PSISample     `json:"ioPSI,omitempty"`
	Sources      []MetricSource `json:"sources"`
	Missing      []string       `json:"missing,omitempty"`
	Quality      Quality        `json:"quality,omitempty"`
}

type Snapshot struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Demo          bool                 `json:"demo"`
	CollectedAt   time.Time            `json:"collectedAt"`
	Window        time.Duration        `json:"window"`
	Interval      time.Duration        `json:"interval"`
	Context       string               `json:"context,omitempty"`
	Cluster       ClusterIdentity      `json:"cluster,omitempty"`
	TelemetryMode TelemetryMode        `json:"telemetryMode,omitempty"`
	Coverage      []Coverage           `json:"coverage,omitempty"`
	Nodes         []NodeInventory      `json:"nodes"`
	Pods          []PodInventory       `json:"pods"`
	Workloads     []WorkloadInventory  `json:"workloads"`
	Samples       []ContainerSample    `json:"samples"`
	Notes         []string             `json:"notes,omitempty"`
	Autoscalers   map[string]string    `json:"autoscalers,omitempty"`
	Scheduling    *SchedulingInventory `json:"scheduling,omitempty"`
}
