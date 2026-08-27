package source_health

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

type State string

const (
	Warming    State = "WARMING"
	Active     State = "ACTIVE"
	Isolated   State = "ISOLATED"
	Recovering State = "RECOVERING"
	Holdover   State = "HOLDOVER"
)

type SourceStatus struct {
	ID            string    `json:"id"`
	Protocol      string    `json:"protocol"`
	Priority      int       `json:"priority"`
	State         State     `json:"state"`
	Score         float64   `json:"score"`
	OffsetNS      float64   `json:"offset_ns"`
	JitterNS      float64   `json:"jitter_ns"`
	Locked        bool      `json:"locked"`
	Successes     int       `json:"successes"`
	Failures      int       `json:"failures"`
	LastSeen      time.Time `json:"last_seen"`
	IsolatedUntil time.Time `json:"isolated_until"`
}
type Policy struct {
	WarmupSamples    int
	FailureThreshold int
	RecoverySamples  int
	Isolation        time.Duration
	StaleAfter       time.Duration
	SwitchMargin     float64
}

type StateObserver interface {
	SourceStateChanged(subject, from, to string, at time.Time)
}

func DefaultPolicy() Policy {
	return Policy{WarmupSamples: 3, FailureThreshold: 3, RecoverySamples: 5, Isolation: 30 * time.Second, StaleAfter: 10 * time.Second, SwitchMargin: 5}
}

type Selector struct {
	mu         sync.Mutex
	policy     Policy
	sources    map[string]SourceStatus
	active     string
	lastSwitch time.Time
	observer   StateObserver
}

func NewSelector(p Policy) *Selector {
	if p.WarmupSamples < 1 {
		p = DefaultPolicy()
	}
	return &Selector{policy: p, sources: map[string]SourceStatus{}}
}
func (s *Selector) SetStateObserver(observer StateObserver) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observer = observer
}
func (s *Selector) Register(id, protocol string, priority int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		return fmt.Errorf("source ID required")
	}
	if protocol != "gps" && protocol != "ptp" && protocol != "ntp" {
		return fmt.Errorf("unsupported protocol %s", protocol)
	}
	if _, ok := s.sources[id]; ok {
		return fmt.Errorf("source already exists")
	}
	s.sources[id] = SourceStatus{ID: id, Protocol: protocol, Priority: priority, State: Warming}
	return nil
}
func (s *Selector) Observe(id string, offset, jitter float64, locked bool, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.sources[id]
	if !ok {
		return fmt.Errorf("unknown source %s", id)
	}
	if math.IsNaN(offset) || math.IsInf(offset, 0) || jitter < 0 {
		return fmt.Errorf("invalid health sample")
	}
	previousState := x.State
	x.OffsetNS = offset
	x.JitterNS = jitter
	x.Locked = locked
	x.LastSeen = at
	if locked {
		x.Successes++
		if x.Failures > 0 {
			x.Failures--
		}
	} else {
		x.Failures++
		x.Successes = 0
	}
	if x.Failures >= s.policy.FailureThreshold {
		x.State = Isolated
		x.IsolatedUntil = at.Add(s.policy.Isolation)
		if s.active == id {
			s.active = ""
		}
	} else if x.State == Isolated && at.After(x.IsolatedUntil) {
		x.State = Recovering
	} else if x.State == Warming && x.Successes >= s.policy.WarmupSamples {
		x.State = Recovering
	} else if x.State == Recovering && x.Successes >= s.policy.RecoverySamples {
		x.State = Active
	}
	x.Score = score(x)
	s.sources[id] = x
	if previousState != x.State && x.State != Isolated && s.observer != nil {
		s.observer.SourceStateChanged(id, string(previousState), string(x.State), at)
	}
	return nil
}
func score(x SourceStatus) float64 {
	base := 100 - float64(x.Priority)
	base -= math.Min(math.Abs(x.OffsetNS)/10000, 40)
	base -= math.Min(x.JitterNS/10000, 30)
	if !x.Locked {
		base -= 50
	}
	if x.State == Isolated {
		base = -1000
	}
	return base
}
func (s *Selector) Select(now time.Time) (SourceStatus, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	eligible := make([]SourceStatus, 0, len(s.sources))
	for id, x := range s.sources {
		if now.Sub(x.LastSeen) > s.policy.StaleAfter {
			x.State = Holdover
			x.Score -= 100
			if s.active == id {
				s.active = ""
			}
			s.sources[id] = x
		}
		if x.State == Active || x.State == Recovering {
			eligible = append(eligible, x)
		}
	}
	sort.SliceStable(eligible, func(i, j int) bool {
		if eligible[i].Score == eligible[j].Score {
			return eligible[i].ID < eligible[j].ID
		}
		return eligible[i].Score > eligible[j].Score
	})
	if len(eligible) == 0 {
		return SourceStatus{}, false
	}
	best := eligible[0]
	if current, ok := s.sources[s.active]; ok && current.Score+s.policy.SwitchMargin >= best.Score && current.State == Active {
		return current, true
	}
	s.active = best.ID
	s.lastSwitch = now
	best.State = Active
	s.sources[best.ID] = best
	return best, true
}
func (s *Selector) Status() []SourceStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]SourceStatus, 0, len(s.sources))
	for _, x := range s.sources {
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
