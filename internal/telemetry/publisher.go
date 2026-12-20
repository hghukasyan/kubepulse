package telemetry

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/kubepulse/kubepulse/internal/retry"
)

type PublishStats struct {
	Attempts     uint64
	Successes    uint64
	Errors       uint64
	Retries      uint64
	Backpressure uint64
	LastBytes    int
	LastLatency  time.Duration
}

type Publisher struct {
	Transport Transport
	Interval  time.Duration
	Jitter    time.Duration
	Attempts  int
	Backoff   time.Duration
	mu        sync.Mutex
	inflight  bool
	stats     PublishStats
}

func NewPublisher(t Transport) *Publisher {
	return &Publisher{
		Transport: t,
		Interval:  60 * time.Second,
		Jitter:    10 * time.Second,
		Attempts:  4,
		Backoff:   200 * time.Millisecond,
	}
}

func (p *Publisher) Stats() PublishStats {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stats
}

func (p *Publisher) NextDelay() time.Duration {
	d := p.Interval
	if d <= 0 {
		d = 60 * time.Second
	}
	if p.Jitter > 0 {
		d += time.Duration(rand.Int63n(int64(p.Jitter) + 1))
	}
	return d
}

func (p *Publisher) Publish(ctx context.Context, namespace, node string, payload Payload, sizeHint int) error {
	p.mu.Lock()
	if p.inflight {
		p.stats.Backpressure++
		p.mu.Unlock()
		return fmt.Errorf("publication already in flight")
	}
	p.inflight = true
	p.stats.Attempts++
	p.stats.LastBytes = sizeHint
	p.mu.Unlock()

	start := time.Now()
	err := retry.Do(ctx, p.attempts(), p.backoff(), func() error {
		return p.Transport.Publish(ctx, namespace, node, payload)
	})

	p.mu.Lock()
	defer p.mu.Unlock()
	p.inflight = false
	p.stats.LastLatency = time.Since(start)
	if err != nil {
		p.stats.Errors++
		return err
	}
	if sized, ok := p.Transport.(interface{ LastPublishBytes() int }); ok {
		if n := sized.LastPublishBytes(); n > 0 {
			p.stats.LastBytes = n
		}
	}
	p.stats.Successes++
	return nil
}

func (p *Publisher) attempts() int {
	if p.Attempts < 1 {
		return 1
	}
	return p.Attempts
}

func (p *Publisher) backoff() time.Duration {
	if p.Backoff <= 0 {
		return 200 * time.Millisecond
	}
	return p.Backoff
}
