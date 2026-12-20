package kubernetes

import (
	"context"
	"fmt"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kubepulse/kubepulse/internal/collector/cadvisor"
	"github.com/kubepulse/kubepulse/pkg/model"
)

type summaryAPI struct {
	Node nodeStats  `json:"node"`
	Pods []podStats `json:"pods"`
}

type nodeStats struct {
	NodeName string    `json:"nodeName"`
	CPU      *cpuStats `json:"cpu"`
	Memory   *memStats `json:"memory"`
}

type podStats struct {
	PodRef     podRef           `json:"podRef"`
	Containers []containerStats `json:"containers"`
}

type podRef struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	UID       string `json:"uid"`
}

type containerStats struct {
	Name   string    `json:"name"`
	CPU    *cpuStats `json:"cpu"`
	Memory *memStats `json:"memory"`
	IO     *ioStats  `json:"io"`
}

type cpuStats struct {
	Time                 time.Time `json:"time"`
	UsageNanoCores       *uint64   `json:"usageNanoCores"`
	UsageCoreNanoSeconds *uint64   `json:"usageCoreNanoSeconds"`
	PSI                  *psiStats `json:"psi"`
}

type memStats struct {
	Time            time.Time `json:"time"`
	UsageBytes      *uint64   `json:"usageBytes"`
	WorkingSetBytes *uint64   `json:"workingSetBytes"`
	RSSBytes        *uint64   `json:"rssBytes"`
	PSI             *psiStats `json:"psi"`
}

type ioStats struct {
	PSI *psiStats `json:"psi"`
}

type psiStats struct {
	Some psiData `json:"some"`
	Full psiData `json:"full"`
}

type psiData struct {
	Total  uint64  `json:"total"`
	Avg10  float64 `json:"avg10"`
	Avg60  float64 `json:"avg60"`
	Avg300 float64 `json:"avg300"`
}

func FetchNodeSummary(context.Context, *Clients, string) (summaryAPI, error) {
	return summaryAPI{}, fmt.Errorf("kubelet proxy access is disabled: nodes/proxy GET is not a read-only permission")
}

func FetchCadvisor(context.Context, *Clients, string) (map[string]cadvisor.Sample, error) {
	return nil, fmt.Errorf("kubelet proxy access is disabled: nodes/proxy GET is not a read-only permission")
}

func SamplesFromSummary(node string, sum summaryAPI, restarts map[string]int32, now time.Time) []model.ContainerSample {
	var out []model.ContainerSample
	for _, pod := range sum.Pods {
		for _, ctr := range pod.Containers {
			s := model.ContainerSample{
				Timestamp:    now,
				Namespace:    pod.PodRef.Namespace,
				Pod:          pod.PodRef.Name,
				PodUID:       pod.PodRef.UID,
				Container:    ctr.Name,
				Node:         node,
				RestartCount: restarts[pod.PodRef.Namespace+"/"+pod.PodRef.Name+"/"+ctr.Name],
				Sources:      []model.MetricSource{model.SourceKubelet},
			}
			if ctr.CPU != nil {
				if !ctr.CPU.Time.IsZero() {
					s.Timestamp = ctr.CPU.Time
				}
				if ctr.CPU.UsageCoreNanoSeconds != nil {
					usec := *ctr.CPU.UsageCoreNanoSeconds / 1000
					s.CPU.UsageUsec = &usec
				}
				s.CPU.UsageNanoCores = ctr.CPU.UsageNanoCores
				if ctr.CPU.PSI != nil {
					p := convertPSI(*ctr.CPU.PSI)
					s.CPUPSI = &p
				}
			}
			if ctr.Memory != nil {
				s.Memory.CurrentBytes = ctr.Memory.UsageBytes
				s.Memory.WorkingSetBytes = ctr.Memory.WorkingSetBytes
				s.Memory.RSSBytes = ctr.Memory.RSSBytes
				if ctr.Memory.PSI != nil {
					p := convertPSI(*ctr.Memory.PSI)
					s.MemoryPSI = &p
				}
			}
			if ctr.IO != nil && ctr.IO.PSI != nil {
				p := convertPSI(*ctr.IO.PSI)
				s.IOPSI = &p
			}
			out = append(out, s)
		}
	}
	return out
}

func convertPSI(p psiStats) model.PSISample {
	return model.PSISample{
		SomeAvg10: p.Some.Avg10, SomeAvg60: p.Some.Avg60, SomeAvg300: p.Some.Avg300, SomeTotal: p.Some.Total,
		FullAvg10: p.Full.Avg10, FullAvg60: p.Full.Avg60, FullAvg300: p.Full.Avg300, FullTotal: p.Full.Total,
	}
}

func MergeCadvisor(samples []model.ContainerSample, cad map[string]cadvisor.Sample) []model.ContainerSample {
	for i := range samples {
		key := samples[i].Namespace + "/" + samples[i].Pod + "/" + samples[i].Container
		c, ok := cad[key]
		if !ok {
			samples[i].Missing = append(samples[i].Missing, "cadvisor")
			continue
		}
		samples[i].Sources = append(samples[i].Sources, model.SourceCadvisor)
		if c.CFSPeriods != nil {
			samples[i].CPU.NrPeriods = c.CFSPeriods
		}
		if c.CFSThrottled != nil {
			samples[i].CPU.NrThrottled = c.CFSThrottled
		}
		if c.CFSThrottledS != nil {
			usec := uint64(*c.CFSThrottledS * 1_000_000)
			samples[i].CPU.ThrottledUsec = &usec
		}
		if samples[i].Memory.WorkingSetBytes == nil && c.WorkingSet != nil {
			samples[i].Memory.WorkingSetBytes = c.WorkingSet
		}
		if c.OOMEvents != nil {
			samples[i].Memory.OOMEvents = c.OOMEvents
		}
	}
	return samples
}

func ProbeStats(ctx context.Context, c *Clients, node string) error {
	_, err := FetchNodeSummary(ctx, c, node)
	return err
}

func ProbeMetricsAPI(ctx context.Context, c *Clients) error {
	_, err := c.Metrics.MetricsV1beta1().NodeMetricses().List(ctx, metav1.ListOptions{Limit: 1})
	return err
}
