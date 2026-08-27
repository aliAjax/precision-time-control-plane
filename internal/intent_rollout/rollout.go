package intent_rollout

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"example.com/precision-time-control-plane/internal/domain"
)

var ErrLeaseExpired = errors.New("rollout lease expired")
var ErrFenced = errors.New("rollout fenced by newer token")

type NodeStatus struct {
	NodeID      string
	IntentID    string
	Token       uint64
	Applied     bool
	Message     string
	UpdatedAt   time.Time
	Attempts    int
	LastFailure string
}

type Plan struct {
	Intent      domain.Intent
	Nodes       []string
	BatchSize   int
	PublishedAt time.Time
	CompletedAt time.Time
	RollbackOf  string
	Statuses    map[string]NodeStatus
	mu          sync.RWMutex
}

func NewPlan(intent domain.Intent, nodes []string, batch int) *Plan {
	if batch < 1 {
		batch = 1
	}
	statuses := make(map[string]NodeStatus, len(nodes))
	for _, n := range nodes {
		statuses[n] = NodeStatus{NodeID: n, IntentID: intent.ID, Token: intent.FencingToken}
	}
	return &Plan{Intent: intent, Nodes: append([]string(nil), nodes...), BatchSize: batch, Statuses: statuses}
}

func (p *Plan) Publish(now time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if now.After(p.Intent.LeaseUntil) {
		return ErrLeaseExpired
	}
	if p.Intent.State != "DRAFT" && p.Intent.State != "PUBLISHED" {
		return fmt.Errorf("cannot publish state %s", p.Intent.State)
	}
	p.Intent.State = "PUBLISHED"
	p.PublishedAt = now.UTC()
	return nil
}

func (p *Plan) Ack(node string, token uint64, applied bool, message string, now time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if now.After(p.Intent.LeaseUntil) {
		return ErrLeaseExpired
	}
	if token != p.Intent.FencingToken {
		return ErrFenced
	}
	s, ok := p.Statuses[node]
	if !ok {
		return fmt.Errorf("unknown node %s", node)
	}
	s.Applied, s.Message, s.UpdatedAt = applied, message, now.UTC()
	s.Attempts++
	if !applied {
		s.LastFailure = message
	}
	p.Statuses[node] = s
	if p.AllAppliedLocked() {
		p.CompletedAt = now.UTC()
		p.Intent.State = "COMPLETED"
	}
	return nil
}

func (p *Plan) AllAppliedLocked() bool {
	if len(p.Statuses) == 0 {
		return false
	}
	for _, s := range p.Statuses {
		if !s.Applied {
			return false
		}
	}
	return true
}
func (p *Plan) AllApplied() bool { p.mu.RLock(); defer p.mu.RUnlock(); return p.AllAppliedLocked() }
func (p *Plan) Snapshot() map[string]NodeStatus {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make(map[string]NodeStatus, len(p.Statuses))
	for k, v := range p.Statuses {
		out[k] = v
	}
	return out
}

type Agent interface {
	Apply(context.Context, domain.Intent, uint64) error
	Rollback(context.Context, domain.Intent, uint64) error
}
type Executor struct {
	Agent      Agent
	Timeout    time.Duration
	RetryLimit int
	Backoff    time.Duration
}

func (e Executor) Execute(ctx context.Context, p *Plan) error {
	if e.Timeout <= 0 {
		e.Timeout = 5 * time.Second
	}
	if e.RetryLimit < 1 {
		e.RetryLimit = 3
	}
	if e.Backoff <= 0 {
		e.Backoff = 100 * time.Millisecond
	}
	for start := 0; start < len(p.Nodes); start += p.BatchSize {
		end := start + p.BatchSize
		if end > len(p.Nodes) {
			end = len(p.Nodes)
		}
		for _, node := range p.Nodes[start:end] {
			var err error
			for attempt := 0; attempt < e.RetryLimit; attempt++ {
				c, cancel := context.WithTimeout(ctx, e.Timeout)
				err = e.Agent.Apply(c, p.Intent, p.Intent.FencingToken)
				cancel()
				if err == nil {
					break
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(e.Backoff * time.Duration(attempt+1)):
				}
			}
			if err != nil {
				_ = p.Ack(node, p.Intent.FencingToken, false, err.Error(), time.Now())
				return fmt.Errorf("node %s: %w", node, err)
			}
			if err = p.Ack(node, p.Intent.FencingToken, true, "applied", time.Now()); err != nil {
				return err
			}
		}
	}
	return nil
}
