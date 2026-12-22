package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

// ValidationReport is the result of checking a saved plan against inventory.
type ValidationReport struct {
	OK        bool      `json:"ok"`
	CheckedAt time.Time `json:"checkedAt"`
	Findings  []string  `json:"findings"`
	Expired   bool      `json:"expired"`
	Drift     bool      `json:"drift"`
}

// LoadPlanJSON loads an exported plan artifact.
func LoadPlanJSON(path string) (OptimizationPlan, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return OptimizationPlan{}, err
	}
	var p OptimizationPlan
	if err := json.Unmarshal(b, &p); err != nil {
		return OptimizationPlan{}, fmt.Errorf("parse plan: %w", err)
	}
	if p.SchemaVersion != 0 && p.SchemaVersion != PlanSchemaVersion {
		return p, fmt.Errorf("unsupported plan schemaVersion %d", p.SchemaVersion)
	}
	return p, nil
}

// Validate checks expiration and optional snapshot drift. Never mutates clusters.
func Validate(p OptimizationPlan, current *model.Snapshot) ValidationReport {
	rep := ValidationReport{CheckedAt: time.Now().UTC(), OK: true}
	if time.Now().UTC().After(p.ExpiresAt) && !p.ExpiresAt.IsZero() {
		rep.Expired = true
		rep.OK = false
		rep.Findings = append(rep.Findings, "plan expired at "+p.ExpiresAt.Format(time.RFC3339))
	}
	if current != nil {
		dig := SnapshotDigest(current)
		if p.Baseline.SnapshotDigest != "" && dig != p.Baseline.SnapshotDigest {
			rep.Drift = true
			rep.OK = false
			rep.Findings = append(rep.Findings, fmt.Sprintf("inventory drift: plan digest %s current %s", p.Baseline.SnapshotDigest, dig))
		}
		if current.Scheduling != nil && !current.Scheduling.Complete {
			rep.Findings = append(rep.Findings, "current scheduling inventory is incomplete")
			rep.OK = false
		}
	} else {
		rep.Findings = append(rep.Findings, "no current snapshot provided; validated expiration only")
	}
	if p.Selected == nil || !p.Selected.Feasible {
		rep.Findings = append(rep.Findings, "plan has no feasible selected scenario")
		rep.OK = false
	}
	if p.ClusterModifications != "None" && p.ClusterModifications != "" {
		rep.Findings = append(rep.Findings, "unexpected clusterModifications field: plans must remain non-executing")
		rep.OK = false
	}
	if rep.OK {
		rep.Findings = append(rep.Findings, "plan is still within TTL and matches provided inventory digest")
	}
	return rep
}
