package demo

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/kubepulse/kubepulse/pkg/model"
)

//go:embed fixtures/snapshot.json
var snapshotJSON []byte

func Snapshot() (*model.Snapshot, error) {
	var s model.Snapshot
	if err := json.Unmarshal(snapshotJSON, &s); err != nil {
		return nil, fmt.Errorf("decode demo snapshot: %w", err)
	}
	s.Demo = true
	s.Notes = appendNote(s.Notes, "DEMO MODE: synthetic fixtures, not live cluster measurements")
	return &s, nil
}

func appendNote(notes []string, note string) []string {
	for _, existing := range notes {
		if existing == note {
			return notes
		}
	}
	return append(notes, note)
}
