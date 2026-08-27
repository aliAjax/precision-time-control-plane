package bmca

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

type Candidate struct {
	Announce    Announce
	ReceivedAt  time.Time
	Interface   string
	Domain      uint8
	Healthy     bool
	Consecutive int
}
type Decision struct {
	Domain     uint8
	Previous   string
	Selected   string
	Reason     string
	At         time.Time
	Generation uint64
	Stable     bool
}
type Engine struct {
	mu            sync.Mutex
	candidates    map[uint8]map[string]Candidate
	selected      map[uint8]string
	generation    map[uint8]uint64
	timeout       time.Duration
	recoveryCount int
	holdDown      time.Duration
	lastSwitch    map[uint8]time.Time
}

func NewEngine(timeout, holdDown time.Duration, recovery int) *Engine {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	if holdDown < 0 {
		holdDown = 0
	}
	if recovery < 1 {
		recovery = 3
	}
	return &Engine{candidates: map[uint8]map[string]Candidate{}, selected: map[uint8]string{}, generation: map[uint8]uint64{}, timeout: timeout, recoveryCount: recovery, holdDown: holdDown, lastSwitch: map[uint8]time.Time{}}
}
func (e *Engine) Observe(domain uint8, a Announce, iface string, at time.Time) error {
	if a.Identity == "" || iface == "" || at.IsZero() {
		return fmt.Errorf("announce identity, interface, and timestamp required")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.candidates[domain] == nil {
		e.candidates[domain] = map[string]Candidate{}
	}
	old := e.candidates[domain][a.Identity]
	consecutive := 1
	if old.Healthy && at.Sub(old.ReceivedAt) <= e.timeout {
		consecutive = old.Consecutive + 1
	}
	e.candidates[domain][a.Identity] = Candidate{Announce: a, ReceivedAt: at, Interface: iface, Domain: domain, Healthy: true, Consecutive: consecutive}
	return nil
}
func (e *Engine) Evaluate(domain uint8, now time.Time) Decision {
	e.mu.Lock()
	defer e.mu.Unlock()
	cs := e.candidates[domain]
	eligible := make([]Candidate, 0, len(cs))
	for id, c := range cs {
		if now.Sub(c.ReceivedAt) > e.timeout {
			c.Healthy = false
			c.Consecutive = 0
			cs[id] = c
		}
		if c.Healthy && c.Consecutive >= e.recoveryCount {
			eligible = append(eligible, c)
		}
	}
	sort.SliceStable(eligible, func(i, j int) bool { return Better(eligible[i].Announce, eligible[j].Announce) })
	previous := e.selected[domain]
	selected := ""
	reason := "no eligible master"
	if len(eligible) > 0 {
		selected = eligible[0].Announce.Identity
		reason = "best priority vector"
	}
	if previous != "" && selected != previous && now.Sub(e.lastSwitch[domain]) < e.holdDown {
		if c, ok := cs[previous]; ok && e.canRetainDuringHoldDown(c) {
			selected = previous
			reason = "hold-down retained current master"
		}
	}
	if selected != previous {
		e.generation[domain]++
		e.lastSwitch[domain] = now
		e.selected[domain] = selected
	}
	return Decision{Domain: domain, Previous: previous, Selected: selected, Reason: reason, At: now, Generation: e.generation[domain], Stable: selected == previous}
}

func (e *Engine) canRetainDuringHoldDown(c Candidate) bool {
	if !c.Healthy {
		return true
	}
	if c.Consecutive < e.recoveryCount {
		return true
	}
	return true
}
func (e *Engine) Partition(domain uint8, iface string, at time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, c := range e.candidates[domain] {
		if c.Interface == iface {
			c.Healthy = false
			c.Consecutive = 0
			c.ReceivedAt = at
			e.candidates[domain][id] = c
		}
	}
}
func (e *Engine) Candidates(domain uint8) []Candidate {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Candidate, 0, len(e.candidates[domain]))
	for _, c := range e.candidates[domain] {
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Announce.Identity < out[j].Announce.Identity })
	return out
}
