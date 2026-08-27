package diagnostics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"example.com/precision-time-control-plane/internal/servo"
)

type Event struct {
	At       time.Time `json:"at"`
	Source   string    `json:"source"`
	OffsetNS float64   `json:"offset_ns"`
	DelayNS  float64   `json:"delay_ns"`
	Locked   bool      `json:"locked"`
}
type Result struct {
	ID             string        `json:"id"`
	Events         int           `json:"events"`
	FinalLevel     string        `json:"final_level"`
	FinalFrequency float64       `json:"final_frequency_ppb"`
	Digest         string        `json:"digest"`
	Duration       time.Duration `json:"duration"`
}
type Replay struct {
	mu      sync.RWMutex
	events  map[string][]Event
	results map[string]Result
	seq     uint64
}

func New() *Replay { return &Replay{events: map[string][]Event{}, results: map[string]Result{}} }
func (r *Replay) Add(id string, e Event) error {
	if id == "" || e.At.IsZero() {
		return fmt.Errorf("id and timestamp are required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.events[id]) >= 100000 {
		return fmt.Errorf("replay event limit exceeded")
	}
	r.events[id] = append(r.events[id], e)
	return nil
}
func (r *Replay) List(id string) []Event {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v := append([]Event(nil), r.events[id]...)
	sort.SliceStable(v, func(i, j int) bool { return v[i].At.Before(v[j].At) })
	return v
}
func (r *Replay) Run(id string) (Result, error) {
	events := r.List(id)
	if len(events) == 0 {
		return Result{}, fmt.Errorf("replay %s has no events", id)
	}
	c := servo.New()
	start := events[0].At
	for _, e := range events {
		c.Update(servo.Sample{OffsetNS: e.OffsetNS, DelayNS: e.DelayNS, At: e.At.UnixNano()})
		if !e.Locked {
			c.Holdover(e.At.Sub(start).Nanoseconds())
		}
	}
	b, _ := json.Marshal(events)
	sum := sha256.Sum256(b)
	r.mu.Lock()
	r.seq++
	res := Result{ID: fmt.Sprintf("replay-%d", r.seq), Events: len(events), FinalLevel: c.Level(), FinalFrequency: c.FrequencyPPB, Digest: hex.EncodeToString(sum[:]), Duration: events[len(events)-1].At.Sub(start)}
	r.results[res.ID] = res
	r.mu.Unlock()
	return res, nil
}
func (r *Replay) Result(id string) (Result, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.results[id]
	return v, ok
}
