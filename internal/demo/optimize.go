package demo

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/kubepulse/kubepulse/pkg/model"
)

//go:embed fixtures/optimize.json
var optimizeJSON []byte

func OptimizeSnapshot() (*model.Snapshot, error) {
	var s model.Snapshot
	if err := json.Unmarshal(optimizeJSON, &s); err != nil {
		return nil, fmt.Errorf("decode optimize demo snapshot: %w", err)
	}
	s.Demo = true
	s.Notes = appendNote(s.Notes, "DEMO MODE: synthetic fixtures, not live cluster measurements")
	return &s, nil
}
