package pricing

import (
	"encoding/json"
	"fmt"
	"os"
)

// File is user-provided. KubePulse never ships cloud list prices.
type File struct {
	Currency      string              `json:"currency"`
	Nodes         map[string]Rate     `json:"nodes"`
	Default       *Rate               `json:"default,omitempty"`
	NodePlans     map[string]NodePlan `json:"nodePlans,omitempty"`
	InstanceTypes map[string]NodePlan `json:"instanceTypes,omitempty"`
}

type Rate struct {
	CPUCoreHour   float64 `json:"cpuCoreHour"`
	MemoryGiBHour float64 `json:"memoryGiBHour"`
}

// NodePlan prices infrastructure, not requested resources.
type NodePlan struct {
	Hourly    *float64 `json:"hourly,omitempty"`
	Monthly   *float64 `json:"monthly,omitempty"`
	Billing   string   `json:"billing,omitempty"` // hourly|monthly|dedicated|spot|prepaid
	Removable *bool    `json:"removable,omitempty"`
}

func Load(path string) (*File, error) {
	if path == "" {
		return nil, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("parse pricing file: %w", err)
	}
	if f.Currency == "" {
		f.Currency = "USD"
	}
	return &f, nil
}

func Hourly(rate Rate, cpuMillis, memBytes int64) float64 {
	cores := float64(cpuMillis) / 1000.0
	gib := float64(memBytes) / (1024 * 1024 * 1024)
	return cores*rate.CPUCoreHour + gib*rate.MemoryGiBHour
}
