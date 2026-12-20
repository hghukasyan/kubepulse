package kubernetes

import (
	"context"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func FetchPodMetrics(ctx context.Context, c *Clients, namespace string) ([]model.ContainerSample, error) {
	ns := namespace
	if ns == "" {
		ns = metav1.NamespaceAll
	}
	list, err := c.Metrics.MetricsV1beta1().PodMetricses(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var out []model.ContainerSample
	for _, pm := range list.Items {
		ts := pm.Timestamp.Time
		if ts.IsZero() {
			ts = now
		}
		for _, ctr := range pm.Containers {
			s := model.ContainerSample{
				Timestamp: ts,
				Namespace: pm.Namespace,
				Pod:       pm.Name,
				Container: ctr.Name,
				Sources:   []model.MetricSource{model.SourceMetrics},
			}
			cpu := ctr.Usage.Cpu().MilliValue()
			nano := uint64(cpu) * 1_000_000
			s.CPU.UsageNanoCores = &nano
			mem := uint64(ctr.Usage.Memory().Value())
			s.Memory.WorkingSetBytes = &mem
			s.Memory.CurrentBytes = &mem
			out = append(out, s)
		}
	}
	return out, nil
}
