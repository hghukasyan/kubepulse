package model

import "time"

const (
	SchemaVersionV1 = 1
	SchemaVersion   = 2
	TelemetryKind   = "kubepulse.telemetry"
)

type TelemetryMode string

const (
	TelemetryInventory     TelemetryMode = "inventory"
	TelemetryMetrics       TelemetryMode = "metrics"
	TelemetryAgent         TelemetryMode = "agent"
	TelemetryKubeletDirect TelemetryMode = "kubelet-direct"
	TelemetryKubeletProxy  TelemetryMode = "kubelet-proxy"
	TelemetryAuto          TelemetryMode = "auto"
)

type ClusterIdentity struct {
	ID      string `json:"id"`
	Context string `json:"context,omitempty"`
	Server  string `json:"server,omitempty"`
}

type NodeIdentity struct {
	Name string `json:"name"`
	UID  string `json:"uid,omitempty"`
}

type Quality struct {
	Missing            []string `json:"missing,omitempty"`
	Unavailable        []string `json:"unavailable,omitempty"`
	Stale              bool     `json:"stale,omitempty"`
	Duplicate          bool     `json:"duplicate,omitempty"`
	OutOfOrder         bool     `json:"outOfOrder,omitempty"`
	Reset              bool     `json:"reset,omitempty"`
	SourceConflict     bool     `json:"sourceConflict,omitempty"`
	Completeness       float64  `json:"completeness,omitempty"`
	IdentityMatched    bool     `json:"identityMatched,omitempty"`
	HistogramEstimate  bool     `json:"histogramEstimate,omitempty"`
	Downsampled        bool     `json:"downsampled,omitempty"`
	CollectionInterval string   `json:"collectionInterval,omitempty"`
}

type CPUMax struct {
	QuotaUsec  *int64 `json:"quotaUsec,omitempty"`
	PeriodUsec *int64 `json:"periodUsec,omitempty"`
	Unlimited  bool   `json:"unlimited,omitempty"`
}

// AgentSample is one container observation from a node agent.
type AgentSample struct {
	Timestamp    time.Time       `json:"timestamp"`
	ClusterID    string          `json:"clusterID"`
	Node         string          `json:"node"`
	PodUID       string          `json:"podUID"`
	ContainerID  string          `json:"containerID"`
	RestartID    string          `json:"restartID"`
	RestartCount *int32          `json:"restartCount,omitempty"`
	CPU          CPUStats        `json:"cpu"`
	CPUMax       *CPUMax         `json:"cpuMax,omitempty"`
	Memory       MemoryStats     `json:"memory"`
	MemoryMax    *uint64         `json:"memoryMaxBytes,omitempty"`
	CPUPSI       *PSISample      `json:"cpuPSI,omitempty"`
	MemoryPSI    *PSISample      `json:"memoryPSI,omitempty"`
	IOPSI        *PSISample      `json:"ioPSI,omitempty"`
	Scheduler    *SchedulerStats `json:"scheduler,omitempty"`
	PSITotalUnit string          `json:"psiTotalUnit,omitempty"`
	Sources      []MetricSource  `json:"sources"`
	Quality      Quality         `json:"quality"`
}

type AgentSnapshot struct {
	SchemaVersion       int                 `json:"schemaVersion"`
	Kind                string              `json:"kind"`
	Cluster             ClusterIdentity     `json:"cluster"`
	Node                NodeIdentity        `json:"node"`
	CollectedAt         time.Time           `json:"collectedAt"`
	ObservationDuration time.Duration       `json:"observationDuration"`
	Samples             []AgentSample       `json:"samples"`
	Scheduler           *SchedulerNodeStats `json:"scheduler,omitempty"`
	Notes               []string            `json:"notes,omitempty"`
}

type Coverage struct {
	Namespace       string        `json:"namespace,omitempty"`
	Workload        string        `json:"workload"`
	Container       string        `json:"container"`
	RequestedWindow time.Duration `json:"requestedWindow"`
	ObservedWindow  time.Duration `json:"observedWindow"`
	ExpectedSamples int           `json:"expectedSamples"`
	ActualSamples   int           `json:"actualSamples"`
	Completeness    float64       `json:"completeness"`
	Stale           bool          `json:"stale"`
}
