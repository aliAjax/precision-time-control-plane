package leap

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

var ErrStrategyUnavailable = errors.New("leap strategy unavailable")

type Direction string

const (
	Insert Direction = "INSERT"
	Delete Direction = "DELETE"
)

type State string

const (
	Announced State = "ANNOUNCED"
	Armed     State = "ARMED"
	Applied   State = "APPLIED"
	Cancelled State = "CANCELLED"
	Expired   State = "EXPIRED"
)

type Event struct {
	ID          string    `json:"id"`
	DomainID    string    `json:"domain_id"`
	Direction   Direction `json:"direction"`
	EffectiveAt time.Time `json:"effective_at"`
	AnnouncedAt time.Time `json:"announced_at"`
	Source      string    `json:"source"`
	State       State     `json:"state"`
	Version     int64     `json:"version"`
	AppliedAt   time.Time `json:"applied_at,omitempty"`
	Reason      string    `json:"reason,omitempty"`
}

func (e Event) Validate(now time.Time) error {
	if e.ID == "" || e.DomainID == "" || e.Source == "" {
		return fmt.Errorf("event ID, domain, and source required")
	}
	if e.Direction != Insert && e.Direction != Delete {
		return fmt.Errorf("unknown leap direction")
	}
	if e.EffectiveAt.Before(now.Add(-time.Minute)) {
		return fmt.Errorf("effective time is in the past")
	}
	return nil
}

type Conflict struct {
	DomainID    string
	FirstID     string
	SecondID    string
	EffectiveAt time.Time
	Reason      string
}
type Strategy interface {
	ApplyLeap(Event) error
	CancelLeap(Event) error
}
type Planner struct {
	mu          sync.RWMutex
	events      map[string]Event
	byDomain    map[string][]string
	armBefore   time.Duration
	expiryAfter time.Duration
	strategy    Strategy
}

func (p *Planner) SetStrategy(strategy Strategy) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if strategy == nil {
		return ErrStrategyUnavailable
	}
	p.strategy = strategy
	return nil
}

func New(armBefore, expiryAfter time.Duration) *Planner {
	if armBefore <= 0 {
		armBefore = 24 * time.Hour
	}
	if expiryAfter <= 0 {
		expiryAfter = time.Hour
	}
	return &Planner{events: map[string]Event{}, byDomain: map[string][]string{}, armBefore: armBefore, expiryAfter: expiryAfter}
}
func (p *Planner) Announce(e Event, now time.Time) (Event, error) {
	if err := e.Validate(now); err != nil {
		return e, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if old, ok := p.events[e.ID]; ok {
		if old.DomainID == e.DomainID && old.Direction == e.Direction && old.EffectiveAt.Equal(e.EffectiveAt) {
			return old, nil
		}
		return e, fmt.Errorf("event ID conflict")
	}
	for _, id := range p.byDomain[e.DomainID] {
		old := p.events[id]
		if old.State != Cancelled && old.State != Expired && abs(old.EffectiveAt.Sub(e.EffectiveAt)) < time.Minute {
			return e, fmt.Errorf("conflicting event %s", old.ID)
		}
	}
	e.State = Announced
	e.AnnouncedAt = now.UTC()
	e.Version = 1
	p.events[e.ID] = e
	p.byDomain[e.DomainID] = append(p.byDomain[e.DomainID], e.ID)
	return e, nil
}
func abs(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
func (p *Planner) Tick(now time.Time) []Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	var changed []Event
	for id, e := range p.events {
		old := e.State
		switch e.State {
		case Announced:
			if !now.Before(e.EffectiveAt.Add(-p.armBefore)) {
				e.State = Armed
			}
		case Armed:
			if !now.Before(e.EffectiveAt) {
				if p.strategy != nil {
					_ = p.strategy.ApplyLeap(e)
				}
				e.State = Applied
				e.AppliedAt = now.UTC()
			}
		case Applied:
			if now.After(e.EffectiveAt.Add(p.expiryAfter)) {
				e.State = Expired
			}
		case Cancelled:
			if p.strategy != nil {
				_ = p.strategy.CancelLeap(e)
			}
		}
		if e.State != old {
			e.Version++
			p.events[id] = e
			changed = append(changed, e)
		}
	}
	sort.Slice(changed, func(i, j int) bool { return changed[i].ID < changed[j].ID })
	return changed
}
func (p *Planner) Cancel(id, reason string, expected int64) (Event, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.events[id]
	if !ok {
		return e, fmt.Errorf("leap event not found")
	}
	if e.Version != expected {
		return e, fmt.Errorf("event version conflict")
	}
	if e.State == Applied || e.State == Expired {
		return e, fmt.Errorf("terminal leap event cannot be cancelled")
	}
	e.State = Cancelled
	e.Reason = reason
	e.Version++
	p.events[id] = e
	return e, nil
}
func (p *Planner) List(domain string) []Event {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]Event, 0)
	for _, id := range p.byDomain[domain] {
		out = append(out, p.events[id])
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].EffectiveAt.Equal(out[j].EffectiveAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].EffectiveAt.Before(out[j].EffectiveAt)
	})
	return out
}
func (p *Planner) Active(domain string, now time.Time) (Event, bool) {
	events := p.List(domain)
	for _, e := range events {
		if (e.State == Announced || e.State == Armed) && now.Before(e.EffectiveAt.Add(p.expiryAfter)) {
			return e, true
		}
	}
	return Event{}, false
}
func SmearOffset(now, start, end time.Time, d Direction) (time.Duration, error) {
	if !end.After(start) {
		return 0, fmt.Errorf("smear end must follow start")
	}
	if now.Before(start) || now.After(end) {
		return 0, nil
	}
	fraction := float64(now.Sub(start)) / float64(end.Sub(start))
	offset := time.Duration(fraction * float64(time.Second))
	if d == Delete {
		offset = -offset
	} else if d != Insert {
		return 0, fmt.Errorf("unknown direction")
	}
	return offset, nil
}
