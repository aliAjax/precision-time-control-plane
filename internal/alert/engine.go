package alert

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

type Severity string

const (
	Info     Severity = "INFO"
	Warning  Severity = "WARNING"
	Critical Severity = "CRITICAL"
)

type Rule struct {
	ID        string        `json:"id"`
	Metric    string        `json:"metric"`
	Operator  string        `json:"operator"`
	Threshold float64       `json:"threshold"`
	For       time.Duration `json:"for"`
	Severity  Severity      `json:"severity"`
	Enabled   bool          `json:"enabled"`
}

func (r Rule) Validate() error {
	if r.ID == "" || r.Metric == "" {
		return fmt.Errorf("rule ID and metric required")
	}
	switch r.Operator {
	case ">", ">=", "<", "<=", "==":
	default:
		return fmt.Errorf("invalid operator")
	}
	if r.For < 0 {
		return fmt.Errorf("duration cannot be negative")
	}
	if r.Severity != Info && r.Severity != Warning && r.Severity != Critical {
		return fmt.Errorf("invalid severity")
	}
	return nil
}

type Sample struct {
	Subject string
	Metric  string
	Value   float64
	At      time.Time
}
type Incident struct {
	ID         string    `json:"id"`
	RuleID     string    `json:"rule_id"`
	Subject    string    `json:"subject"`
	Severity   Severity  `json:"severity"`
	State      string    `json:"state"`
	Value      float64   `json:"value"`
	StartedAt  time.Time `json:"started_at"`
	FiredAt    time.Time `json:"fired_at"`
	ResolvedAt time.Time `json:"resolved_at,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}
type pending struct {
	since time.Time
	value float64
}
type Engine struct {
	mu        sync.Mutex
	rules     map[string]Rule
	pending   map[string]pending
	incidents map[string]Incident
	seq       uint64
}

func New() *Engine {
	return &Engine{rules: map[string]Rule{}, pending: map[string]pending{}, incidents: map[string]Incident{}}
}
func (e *Engine) PutRule(r Rule) error {
	if err := r.Validate(); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.rules[r.ID] = r
	return nil
}
func alertKey(rule, subject string) string { return rule + "\x00" + subject }
func compare(v float64, op string, t float64) bool {
	switch op {
	case ">":
		return v > t
	case ">=":
		return v >= t
	case "<":
		return v < t
	case "<=":
		return v <= t
	case "==":
		return v == t
	}
	return false
}
func (e *Engine) Evaluate(s Sample) []Incident {
	e.mu.Lock()
	defer e.mu.Unlock()
	var changes []Incident
	for _, r := range e.rules {
		if !r.Enabled || r.Metric != s.Metric {
			continue
		}
		key := alertKey(r.ID, s.Subject)
		match := compare(s.Value, r.Operator, r.Threshold)
		inc, open := e.incidents[key]
		if !match {
			delete(e.pending, key)
			if open && inc.State == "FIRING" {
				inc.State = "RESOLVED"
				inc.Value = s.Value
				inc.ResolvedAt = s.At
				inc.UpdatedAt = s.At
				e.incidents[key] = inc
				changes = append(changes, inc)
			}
			continue
		}
		if open && inc.State == "FIRING" {
			inc.Value = s.Value
			inc.UpdatedAt = s.At
			e.incidents[key] = inc
			continue
		}
		p, ok := e.pending[key]
		if !ok {
			e.pending[key] = pending{since: s.At, value: s.Value}
			if r.For > 0 {
				continue
			}
			p = e.pending[key]
		}
		if s.At.Sub(p.since) >= r.For {
			e.seq++
			inc = Incident{ID: fmt.Sprintf("incident-%08d", e.seq), RuleID: r.ID, Subject: s.Subject, Severity: r.Severity, State: "FIRING", Value: s.Value, StartedAt: p.since, FiredAt: s.At, UpdatedAt: s.At}
			e.incidents[key] = inc
			delete(e.pending, key)
			changes = append(changes, inc)
		}
	}
	return changes
}

func (e *Engine) SourceStateChanged(subject, from, to string, at time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	key := alertKey("source-isolation", subject)
	inc, open := e.incidents[key]
	switch to {
	case "ISOLATED":
		e.seq++
		inc = Incident{ID: fmt.Sprintf("incident-%08d", e.seq), RuleID: "source-isolation", Subject: subject, Severity: Critical, State: "FIRING", StartedAt: at, FiredAt: at, UpdatedAt: at}
		e.incidents[key] = inc
		return
	case "ACTIVE":
		_ = from
		_ = open
		return
	default:
		return
	}
}
func (e *Engine) Active() []Incident {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Incident, 0)
	for _, i := range e.incidents {
		if i.State == "FIRING" {
			out = append(out, i)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Severity == out[j].Severity {
			return out[i].ID < out[j].ID
		}
		return severityRank(out[i].Severity) > severityRank(out[j].Severity)
	})
	return out
}
func severityRank(s Severity) int {
	switch s {
	case Critical:
		return 3
	case Warning:
		return 2
	default:
		return 1
	}
}
func (e *Engine) Rules() []Rule {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Rule, 0, len(e.rules))
	for _, r := range e.rules {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
