package repository

import (
	"example.com/precision-time-control-plane/internal/domain"
	"fmt"
	"sync"
	"time"
)

type Store struct {
	mu        sync.RWMutex
	domains   map[string]domain.TimeDomain
	clocks    map[string]domain.Clock
	ports     map[string]domain.ClockPort
	sources   map[string]domain.Source
	leaps     map[string]domain.LeapEvent
	intents   map[string]domain.Intent
	acks      []domain.Ack
	anomalies []domain.Anomaly
	audit     []domain.AuditEvent
	seq       uint64
}

func NewMemory() *Store {
	return &Store{domains: map[string]domain.TimeDomain{}, clocks: map[string]domain.Clock{}, ports: map[string]domain.ClockPort{}, sources: map[string]domain.Source{}, leaps: map[string]domain.LeapEvent{}, intents: map[string]domain.Intent{}}
}
func (s *Store) next(prefix string) string { s.seq++; return fmt.Sprintf("%s-%08d", prefix, s.seq) }
func (s *Store) CreateDomain(d domain.TimeDomain) domain.TimeDomain {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.ID == "" {
		d.ID = s.next("td")
	}
	now := time.Now().UTC()
	d.CreatedAt = now
	d.UpdatedAt = now
	d.Version = 1
	s.domains[d.ID] = d
	return d
}
func (s *Store) ListDomains() []domain.TimeDomain {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.TimeDomain, 0, len(s.domains))
	for _, d := range s.domains {
		out = append(out, d)
	}
	return out
}
func (s *Store) PutClock(c domain.Clock) domain.Clock {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.ID == "" {
		c.ID = s.next("clk")
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}
	c.Version++
	s.clocks[c.ID] = c
	return c
}
func (s *Store) ListClocks() []domain.Clock {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Clock, 0, len(s.clocks))
	for _, c := range s.clocks {
		out = append(out, c)
	}
	return out
}
func (s *Store) PutPort(p domain.ClockPort) domain.ClockPort {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		p.ID = s.next("port")
	}
	p.Version++
	s.ports[p.ID] = p
	return p
}
func (s *Store) ListPorts() []domain.ClockPort {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.ClockPort, 0, len(s.ports))
	for _, p := range s.ports {
		out = append(out, p)
	}
	return out
}
func (s *Store) PutSource(x domain.Source) domain.Source {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x.ID == "" {
		x.ID = s.next("src")
	}
	s.sources[x.ID] = x
	return x
}
func (s *Store) ListSources() []domain.Source {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Source, 0, len(s.sources))
	for _, x := range s.sources {
		out = append(out, x)
	}
	return out
}
func (s *Store) PutLeap(x domain.LeapEvent) domain.LeapEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x.ID == "" {
		x.ID = s.next("leap")
	}
	s.leaps[x.ID] = x
	return x
}
func (s *Store) ListLeaps() []domain.LeapEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.LeapEvent, 0, len(s.leaps))
	for _, x := range s.leaps {
		out = append(out, x)
	}
	return out
}
func (s *Store) PutIntent(x domain.Intent) domain.Intent {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x.ID == "" {
		x.ID = s.next("intent")
	}
	if x.CreatedAt.IsZero() {
		x.CreatedAt = time.Now().UTC()
	}
	x.UpdatedAt = time.Now().UTC()
	s.intents[x.ID] = x
	return x
}
func (s *Store) GetIntent(id string) (domain.Intent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	x, ok := s.intents[id]
	return x, ok
}
func (s *Store) AddAck(a domain.Ack) { s.mu.Lock(); defer s.mu.Unlock(); s.acks = append(s.acks, a) }
func (s *Store) ListAcks() []domain.Ack {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Ack(nil), s.acks...)
}
func (s *Store) AddAnomaly(a domain.Anomaly) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.anomalies = append(s.anomalies, a)
}
func (s *Store) ListAnomalies() []domain.Anomaly {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Anomaly(nil), s.anomalies...)
}
func (s *Store) AddAudit(a domain.AuditEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audit = append(s.audit, a)
}
func (s *Store) ListAudit() []domain.AuditEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.AuditEvent(nil), s.audit...)
}
