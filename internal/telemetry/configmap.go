package telemetry

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/kubepulse/kubepulse/internal/history"
	"github.com/kubepulse/kubepulse/pkg/model"
)

const (
	LabelName     = "app.kubernetes.io/name"
	LabelKind     = "kubepulse.io/kind"
	LabelNode     = "kubepulse.io/node"
	KindValue     = "telemetry"
	DefaultBudget = 512 << 10
	HardLimit     = 1 << 20
	StaleAfter    = 3 * time.Minute
)

func ConfigMapName(node string) string {
	n := strings.ToLower(node)
	n = strings.ReplaceAll(n, "_", "-")
	return "kubepulse-telemetry-" + n
}

type Bundle struct {
	Snapshots []*model.AgentSnapshot
	Exports   []*history.Export
	Notes     []string
}

type ConfigMapTransport struct {
	Client    kubernetes.Interface
	Budget    int
	Now       func() time.Time
	lastBytes int
}

func (t *ConfigMapTransport) LastPublishBytes() int {
	if t == nil {
		return 0
	}
	return t.lastBytes
}

func NewConfigMapTransport(client kubernetes.Interface, budget int) *ConfigMapTransport {
	if budget <= 0 {
		budget = DefaultBudget
	}
	if budget > HardLimit {
		budget = HardLimit
	}
	return &ConfigMapTransport{Client: client, Budget: budget, Now: func() time.Time { return time.Now().UTC() }}
}

func (t *ConfigMapTransport) Publish(ctx context.Context, namespace, node string, payload Payload) error {
	if namespace == "" {
		namespace = "kubepulse"
	}
	if payload.Snapshot == nil {
		return fmt.Errorf("snapshot is required")
	}
	if payload.Snapshot.SchemaVersion != model.SchemaVersion {
		return fmt.Errorf("unsupported snapshot schema %d", payload.Snapshot.SchemaVersion)
	}
	snapBytes, err := json.Marshal(payload.Snapshot)
	if err != nil {
		return err
	}
	data := map[string]string{"snapshot.json": string(snapBytes)}
	if payload.Summary != nil {
		if payload.Summary.SchemaVersion != 0 && payload.Summary.SchemaVersion != 1 && payload.Summary.SchemaVersion != 2 {
			return fmt.Errorf("unsupported history schema %d", payload.Summary.SchemaVersion)
		}
		histBytes, err := json.Marshal(payload.Summary)
		if err != nil {
			return err
		}
		if payloadSize(map[string]string{"snapshot.json": string(snapBytes), "history.json": string(histBytes)}) > t.budget() {
			encoded, err := gzipBase64(histBytes)
			if err != nil {
				return err
			}
			if payloadSize(map[string]string{"snapshot.json": string(snapBytes), "history.json.gz": encoded}) <= t.budget() {
				data["history.json.gz"] = encoded
			} else {
				incomplete := *payload.Summary
				incomplete.Series = nil
				incomplete.Summaries = nil
				incomplete.Truncated = true
				incomplete.IncompleteCoverage = true
				incomplete.IncompleteReason = "published history exceeded the ConfigMap payload budget; node history remains local"
				histBytes, err = json.Marshal(&incomplete)
				if err != nil {
					return err
				}
				if payloadSize(map[string]string{"snapshot.json": string(snapBytes), "history.json": string(histBytes)}) > t.budget() {
					return fmt.Errorf("telemetry payload exceeds budget %d", t.budget())
				}
				data["history.json"] = string(histBytes)
			}
		} else {
			data["history.json"] = string(histBytes)
		}
	}
	if payloadSize(data) > t.budget() {
		return fmt.Errorf("telemetry payload %d bytes exceeds budget %d", payloadSize(data), t.budget())
	}
	if payloadSize(data) > HardLimit {
		return fmt.Errorf("telemetry payload exceeds Kubernetes ConfigMap limit")
	}
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ConfigMapName(node),
			Namespace: namespace,
			Labels: map[string]string{
				LabelName: "kubepulse",
				LabelKind: KindValue,
				LabelNode: node,
			},
		},
		Data: data,
	}
	_, err = t.Client.CoreV1().ConfigMaps(namespace).Update(ctx, cm, metav1.UpdateOptions{})
	if apierrors.IsNotFound(err) {
		_, err = t.Client.CoreV1().ConfigMaps(namespace).Create(ctx, cm, metav1.CreateOptions{})
	}
	if err == nil {
		t.lastBytes = payloadSize(data)
	}
	return err
}

func (t *ConfigMapTransport) Fetch(ctx context.Context, namespace string) (Bundle, error) {
	if namespace == "" {
		namespace = "kubepulse"
	}
	list, err := t.Client.CoreV1().ConfigMaps(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: LabelName + "=kubepulse," + LabelKind + "=" + KindValue,
	})
	if err != nil {
		return Bundle{}, err
	}
	now := t.Now()
	var out Bundle
	for i := range list.Items {
		cm := &list.Items[i]
		if raw := cm.Data["snapshot.json"]; raw != "" {
			var snap model.AgentSnapshot
			if err := json.Unmarshal([]byte(raw), &snap); err != nil {
				out.Notes = append(out.Notes, fmt.Sprintf("skip corrupt snapshot in %s: %v", cm.Name, err))
				continue
			}
			if snap.SchemaVersion != model.SchemaVersion {
				out.Notes = append(out.Notes, fmt.Sprintf("skip unsupported snapshot schema in %s", cm.Name))
				continue
			}
			if snap.CollectedAt.IsZero() || now.Sub(snap.CollectedAt) > StaleAfter {
				out.Notes = append(out.Notes, fmt.Sprintf("stale telemetry from node %s", cm.Labels[LabelNode]))
			}
			out.Snapshots = append(out.Snapshots, &snap)
		}
		if raw, err := historyPayload(cm.Data); err != nil {
			out.Notes = append(out.Notes, fmt.Sprintf("skip corrupt history in %s: %v", cm.Name, err))
		} else if raw != "" {
			var exp history.Export
			if err := json.Unmarshal([]byte(raw), &exp); err != nil {
				out.Notes = append(out.Notes, fmt.Sprintf("skip corrupt history in %s: %v", cm.Name, err))
				continue
			}
			if exp.SchemaVersion != 0 && exp.SchemaVersion != 1 && exp.SchemaVersion != 2 {
				out.Notes = append(out.Notes, fmt.Sprintf("skip unsupported history schema in %s", cm.Name))
				continue
			}
			if exp.IncompleteCoverage || exp.Truncated {
				reason := exp.IncompleteReason
				if reason == "" {
					reason = "history export incomplete for node " + cm.Labels[LabelNode]
				}
				out.Notes = append(out.Notes, reason)
			}
			out.Exports = append(out.Exports, &exp)
		}
	}
	if len(out.Snapshots) == 0 && len(out.Exports) == 0 {
		out.Notes = append(out.Notes, "no cluster telemetry ConfigMaps found in namespace "+namespace)
	}
	return out, nil
}

func (t *ConfigMapTransport) budget() int {
	if t.Budget <= 0 {
		return DefaultBudget
	}
	return t.Budget
}

func payloadSize(data map[string]string) int {
	n := 0
	for k, v := range data {
		n += len(k) + len(v)
	}
	return n
}

func gzipBase64(in []byte) (string, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(in); err != nil {
		_ = zw.Close()
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func historyPayload(data map[string]string) (string, error) {
	if raw := data["history.json"]; raw != "" {
		return raw, nil
	}
	encoded := data["history.json.gz"]
	if encoded == "" {
		return "", nil
	}
	compressed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	zr, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return "", err
	}
	const maxDecompressed = 8 << 20
	plain, err := io.ReadAll(io.LimitReader(zr, maxDecompressed+1))
	closeErr := zr.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if len(plain) > maxDecompressed {
		return "", fmt.Errorf("decompressed history exceeds safety limit")
	}
	return string(plain), nil
}

// Publish keeps the previous helper signature for tests and callers.
func Publish(ctx context.Context, client kubernetes.Interface, namespace, node string, snap *model.AgentSnapshot, exp *history.Export) error {
	return NewConfigMapTransport(client, DefaultBudget).Publish(ctx, namespace, node, Payload{Snapshot: snap, Summary: exp})
}

func Fetch(ctx context.Context, client kubernetes.Interface, namespace string) (Bundle, error) {
	return NewConfigMapTransport(client, DefaultBudget).Fetch(ctx, namespace)
}
