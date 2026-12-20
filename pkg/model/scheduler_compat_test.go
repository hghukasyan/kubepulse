package model

import (
	"encoding/json"
	"testing"
	"time"
)

func TestSnapshotV2WithoutSchedulerRemainsReadable(t *testing.T) {
	raw := []byte(`{"schemaVersion":2,"demo":false,"collectedAt":"2026-12-20T18:00:00Z","window":0,"interval":0,"nodes":[],"pods":[],"workloads":[],"samples":[{"timestamp":"2026-12-20T18:00:00Z","namespace":"n","pod":"p","container":"c","restartCount":0,"cpu":{},"memory":{},"sources":["cgroupv2"]}]}`)
	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	if snap.SchemaVersion != 2 || len(snap.Samples) != 1 {
		t.Fatalf("%+v", snap)
	}
	if snap.Samples[0].Scheduler != nil {
		t.Fatal("missing scheduler field must stay nil")
	}
}

func TestAgentSnapshotSchedulerRoundTrip(t *testing.T) {
	zero := uint64(0)
	in := AgentSnapshot{
		SchemaVersion: 2,
		Kind:          TelemetryKind,
		CollectedAt:   time.Unix(0, 0).UTC(),
		Samples: []AgentSample{{
			Timestamp: time.Unix(0, 0).UTC(),
			Scheduler: &SchedulerStats{WaitEvents: &zero, WaitHistogram: make([]uint64, SchedulerHistSlots)},
		}},
		Scheduler: &SchedulerNodeStats{Enabled: true, MapCapacity: 32768},
	}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out AgentSnapshot
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.Samples[0].Scheduler == nil || out.Samples[0].Scheduler.WaitEvents == nil || *out.Samples[0].Scheduler.WaitEvents != 0 {
		t.Fatalf("measured zero was lost: %+v", out.Samples[0].Scheduler)
	}
	if out.Scheduler == nil || !out.Scheduler.Enabled {
		t.Fatal("node scheduler stats missing")
	}
}
