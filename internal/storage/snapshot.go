package storage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func Load(path string) (*model.Snapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	payload, err := verifiedPayload(b)
	if err != nil {
		return nil, err
	}
	var s model.Snapshot
	if err := json.Unmarshal(payload, &s); err != nil {
		return nil, fmt.Errorf("decode snapshot: %w", err)
	}
	if s.SchemaVersion == 0 {
		s.SchemaVersion = model.SchemaVersionV1
	}
	if s.SchemaVersion != model.SchemaVersionV1 && s.SchemaVersion != model.SchemaVersion {
		return nil, fmt.Errorf("unsupported snapshot schema %d", s.SchemaVersion)
	}
	return &s, nil
}

func Save(path string, s *model.Snapshot) error {
	if s.SchemaVersion == 0 {
		s.SchemaVersion = model.SchemaVersion
	}
	b, err := encodeEnvelope(s)
	if err != nil {
		return err
	}
	if path == "/dev/stdout" {
		_, err := os.Stdout.Write(b)
		return err
	}
	return atomicWrite(path, b)
}

func LoadAgent(path string) (*model.AgentSnapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	payload, err := verifiedPayload(b)
	if err != nil {
		return nil, err
	}
	var s model.AgentSnapshot
	if err := json.Unmarshal(payload, &s); err != nil {
		return nil, fmt.Errorf("decode agent snapshot: %w", err)
	}
	if s.SchemaVersion != model.SchemaVersion {
		return nil, fmt.Errorf("unsupported agent snapshot schema %d", s.SchemaVersion)
	}
	if s.Kind != "" && s.Kind != model.TelemetryKind {
		return nil, fmt.Errorf("unexpected snapshot kind %q", s.Kind)
	}
	return &s, nil
}

func SaveAgent(path string, s *model.AgentSnapshot) error {
	s.SchemaVersion = model.SchemaVersion
	s.Kind = model.TelemetryKind
	b, err := encodeEnvelope(s)
	if err != nil {
		return err
	}
	if path == "/dev/stdout" {
		_, err := os.Stdout.Write(b)
		return err
	}
	return atomicWrite(path, b)
}

// encodeEnvelope writes {"checksum":"...","payload":<raw json>} without a second
// encoding pass over the payload. Checksum input remains the payload bytes.
func encodeEnvelope(v any) ([]byte, error) {
	payload, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(payload)
	checksum := hex.EncodeToString(sum[:])
	out := make([]byte, 0, len(payload)+len(checksum)+32)
	out = append(out, `{"checksum":"`...)
	out = append(out, checksum...)
	out = append(out, `","payload":`...)
	out = append(out, payload...)
	out = append(out, '}', '\n')
	return out, nil
}

func PayloadSize(v any) (int, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return 0, err
	}
	return len(b), nil
}

func verifiedPayload(b []byte) ([]byte, error) {
	checksum, payload, ok := extractEnvelope(b)
	if !ok {
		return b, nil
	}
	sum := sha256.Sum256(payload)
	if hex.EncodeToString(sum[:]) != checksum {
		return nil, fmt.Errorf("snapshot checksum mismatch")
	}
	return payload, nil
}

func extractEnvelope(b []byte) (string, []byte, bool) {
	b = bytes.TrimSpace(b)
	key := []byte(`"checksum":"`)
	i := bytes.Index(b, key)
	if i < 0 {
		return "", nil, false
	}
	rest := b[i+len(key):]
	end := bytes.IndexByte(rest, '"')
	if end <= 0 {
		return "", nil, false
	}
	checksum := string(rest[:end])
	pkey := []byte(`"payload":`)
	j := bytes.Index(b, pkey)
	if j < 0 {
		return "", nil, false
	}
	payload := bytes.TrimSpace(b[j+len(pkey):])
	if len(payload) == 0 {
		return "", nil, false
	}
	if payload[len(payload)-1] == '}' {
		payload = bytes.TrimSpace(payload[:len(payload)-1])
	}
	return checksum, payload, len(payload) > 0
}

func atomicWrite(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kubepulse-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func WriteAtomic(path string, b []byte) error {
	return atomicWrite(path, b)
}
