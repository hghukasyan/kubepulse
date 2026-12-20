package kubernetes

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/kubepulse/kubepulse/internal/collector/cadvisor"
	"github.com/kubepulse/kubepulse/internal/retry"
	"github.com/kubepulse/kubepulse/pkg/model"
)

// FetchNodeSummaryDirect talks to the kubelet HTTPS API with certificate
// verification enabled. It never disables TLS verification.
func FetchNodeSummaryDirect(ctx context.Context, c *Clients, nodeName, nodeIP string) (summaryAPI, error) {
	raw, err := kubeletGET(ctx, c, nodeName, nodeIP, "/stats/summary")
	if err != nil {
		return summaryAPI{}, err
	}
	var sum summaryAPI
	if err := json.Unmarshal(raw, &sum); err != nil {
		return summaryAPI{}, fmt.Errorf("decode summary for %s: %w", nodeName, err)
	}
	return sum, nil
}

func FetchCadvisorDirect(ctx context.Context, c *Clients, nodeName, nodeIP string) (map[string]cadvisor.Sample, error) {
	raw, err := kubeletGET(ctx, c, nodeName, nodeIP, "/metrics/cadvisor")
	if err != nil {
		return nil, err
	}
	return cadvisor.Parse(string(raw)), nil
}

func kubeletGET(ctx context.Context, c *Clients, nodeName, nodeIP, path string) ([]byte, error) {
	if nodeIP == "" {
		return nil, fmt.Errorf("node %s has no InternalIP", nodeName)
	}
	if c.Config.Insecure {
		return nil, fmt.Errorf("TLS verification is required for kubelet access")
	}
	tlsCfg, err := kubeletTLS(c, nodeName)
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: tlsCfg,
			DialContext:     (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		},
	}
	url := "https://" + net.JoinHostPort(nodeIP, "10250") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if c.Config.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.Config.BearerToken)
	}
	var body []byte
	err = retry.Do(ctx, 3, 200*time.Millisecond, func() error {
		resp, err := client.Do(req.Clone(ctx))
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		if err != nil {
			return err
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			return fmt.Errorf("kubelet %s %s: HTTP %d", nodeName, path, resp.StatusCode)
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("kubelet %s %s: HTTP %d", nodeName, path, resp.StatusCode)
		}
		body = b
		return nil
	})
	return body, err
}

func kubeletTLS(c *Clients, nodeName string) (*tls.Config, error) {
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: nodeName,
	}
	if len(c.Config.CAData) > 0 {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(c.Config.CAData) {
			return nil, fmt.Errorf("invalid cluster CA data")
		}
		cfg.RootCAs = pool
	} else if c.Config.CAFile != "" {
		// rest.Config usually materializes CAData; keep file support explicit.
		return nil, fmt.Errorf("cluster CA file present but CA data was not loaded")
	}
	if len(c.Config.CertData) > 0 && len(c.Config.KeyData) > 0 {
		cert, err := tls.X509KeyPair(c.Config.CertData, c.Config.KeyData)
		if err != nil {
			return nil, err
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	return cfg, nil
}

func FetchDirectAll(ctx context.Context, c *Clients, nodes []model.NodeInventory, restarts map[string]int32, now time.Time, limit int) ([]model.ContainerSample, error) {
	if limit < 1 {
		limit = 1
	}
	sem := make(chan struct{}, limit)
	type result struct {
		samples []model.ContainerSample
		err     error
	}
	ch := make(chan result, len(nodes))
	for _, n := range nodes {
		n := n
		sem <- struct{}{}
		go func() {
			defer func() { <-sem }()
			sum, err := FetchNodeSummaryDirect(ctx, c, n.Name, n.InternalIP)
			if err != nil {
				ch <- result{err: fmt.Errorf("direct kubelet stats for %s: %w", n.Name, err)}
				return
			}
			samples := SamplesFromSummary(n.Name, sum, restarts, now)
			if cad, err := FetchCadvisorDirect(ctx, c, n.Name, n.InternalIP); err == nil {
				samples = MergeCadvisor(samples, cad)
			}
			ch <- result{samples: samples}
		}()
	}
	var all []model.ContainerSample
	var first error
	for range nodes {
		r := <-ch
		if r.err != nil && first == nil {
			first = r.err
			continue
		}
		all = append(all, r.samples...)
	}
	return all, first
}
