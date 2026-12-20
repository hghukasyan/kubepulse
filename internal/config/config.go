package config

import (
	"os"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

type Config struct {
	Kubeconfig              string
	Context                 string
	Namespace               string
	LabelSelector           string
	Output                  string
	NoColor                 bool
	Demo                    bool
	Duration                time.Duration
	Interval                time.Duration
	PricingFile             string
	SnapshotFile            string
	CgroupRoot              string
	IncludeSystem           bool
	TelemetryMode           model.TelemetryMode
	AgentSnapshots          []string
	HistoryDir              string
	ObservationWin          string
	ClusterID               string
	AllowStaleAgent         bool
	WriteSnapshot           string
	TelemetryNamespace      string
	DisableClusterTelemetry bool
}

func Default() Config {
	return Config{
		Output:             "table",
		Duration:           60 * time.Second,
		Interval:           10 * time.Second,
		NoColor:            os.Getenv("NO_COLOR") != "" || os.Getenv("CI") != "",
		TelemetryMode:      model.TelemetryAuto,
		ObservationWin:     "15m",
		TelemetryNamespace: "kubepulse",
	}
}
