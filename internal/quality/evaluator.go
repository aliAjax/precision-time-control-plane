package quality

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

type Measurement struct {
	ClockID      string    `json:"clock_id"`
	SourceID     string    `json:"source_id"`
	OffsetNS     float64   `json:"offset_ns"`
	DelayNS      float64   `json:"delay_ns"`
	FrequencyPPB float64   `json:"frequency_ppb"`
	Locked       bool      `json:"locked"`
	At           time.Time `json:"at"`
}
type Thresholds struct {
	ExcellentOffsetNS float64
	GoodOffsetNS      float64
	FailedOffsetNS    float64
	ExcellentJitterNS float64
	GoodJitterNS      float64
	MaxFrequencyPPB   float64
	StaleAfter        time.Duration
	MinSamples        int
}

func DefaultThresholds() Thresholds {
	return Thresholds{ExcellentOffsetNS: 1000, GoodOffsetNS: 100000, FailedOffsetNS: 10000000, ExcellentJitterNS: 500, GoodJitterNS: 50000, MaxFrequencyPPB: 500000, StaleAfter: 30 * time.Second, MinSamples: 3}
}
func (t Thresholds) Validate() error {
	if t.ExcellentOffsetNS <= 0 || t.GoodOffsetNS < t.ExcellentOffsetNS || t.FailedOffsetNS < t.GoodOffsetNS {
		return fmt.Errorf("offset thresholds must be increasing")
	}
	if t.StaleAfter <= 0 || t.MinSamples < 1 {
		return fmt.Errorf("staleness and sample constraints invalid")
	}
	return nil
}

type Explanation struct {
	Code    string  `json:"code"`
	Message string  `json:"message"`
	Value   float64 `json:"value,omitempty"`
	Limit   float64 `json:"limit,omitempty"`
}
type Snapshot struct {
	ClockID      string        `json:"clock_id"`
	Level        string        `json:"level"`
	Score        float64       `json:"score"`
	OffsetP50    float64       `json:"offset_p50_ns"`
	OffsetP95    float64       `json:"offset_p95_ns"`
	DelayP95     float64       `json:"delay_p95_ns"`
	Jitter       float64       `json:"jitter_ns"`
	FrequencyPPB float64       `json:"frequency_ppb"`
	LockedRatio  float64       `json:"locked_ratio"`
	Samples      int           `json:"samples"`
	WindowStart  time.Time     `json:"window_start"`
	WindowEnd    time.Time     `json:"window_end"`
	Explanations []Explanation `json:"explanations"`
}
type Evaluator struct {
	mu       sync.RWMutex
	limits   Thresholds
	capacity int
	byClock  map[string][]Measurement
}

func New(limits Thresholds, capacity int) (*Evaluator, error) {
	if err := limits.Validate(); err != nil {
		return nil, err
	}
	if capacity < limits.MinSamples {
		capacity = limits.MinSamples
	}
	return &Evaluator{limits: limits, capacity: capacity, byClock: map[string][]Measurement{}}, nil
}
func (e *Evaluator) Observe(m Measurement) error {
	if m.ClockID == "" || m.At.IsZero() {
		return fmt.Errorf("clock ID and timestamp required")
	}
	if !finite(m.OffsetNS) || !finite(m.DelayNS) || !finite(m.FrequencyPPB) {
		return fmt.Errorf("measurement contains non-finite value")
	}
	if m.DelayNS < 0 {
		return fmt.Errorf("path delay must be non-negative")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	samples := e.byClock[m.ClockID]
	samples = append(samples, m)
	if len(samples) > e.capacity {
		samples = append([]Measurement(nil), samples[len(samples)-e.capacity:]...)
	}
	e.byClock[m.ClockID] = samples
	return nil
}
func ownMeasurements(src []Measurement, capacity int) []Measurement {
	if len(src) > capacity {
		src = src[len(src)-capacity:]
	}
	return src
}
func copyMeasurements(src []Measurement) []Measurement { return src }
func (e *Evaluator) ObserveBatch(clockID string, measurements []Measurement) error {
	if clockID == "" || len(measurements) == 0 {
		return fmt.Errorf("clock ID and measurements required")
	}
	for _, m := range measurements {
		if m.ClockID != clockID || m.At.IsZero() || !finite(m.OffsetNS) || !finite(m.DelayNS) || !finite(m.FrequencyPPB) || m.DelayNS < 0 {
			return fmt.Errorf("invalid measurement batch")
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.byClock[clockID] = ownMeasurements(measurements, e.capacity)
	return nil
}
func (e *Evaluator) Measurements(clockID string) []Measurement {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return copyMeasurements(e.byClock[clockID])
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func (e *Evaluator) Evaluate(clockID string, now time.Time) (Snapshot, error) {
	e.mu.RLock()
	samples := e.byClock[clockID]
	e.mu.RUnlock()
	if len(samples) == 0 {
		return Snapshot{}, fmt.Errorf("clock %s has no measurements", clockID)
	}
	sort.SliceStable(samples, func(i, j int) bool { return samples[i].At.Before(samples[j].At) })
	offsets := make([]float64, 0, len(samples))
	delays := make([]float64, 0, len(samples))
	var locked int
	var freq float64
	for _, m := range samples {
		offsets = append(offsets, math.Abs(m.OffsetNS))
		delays = append(delays, m.DelayNS)
		if m.Locked {
			locked++
		}
		freq = m.FrequencyPPB
	}
	s := Snapshot{ClockID: clockID, OffsetP50: percentile(offsets, .5), OffsetP95: percentile(offsets, .95), DelayP95: percentile(delays, .95), Jitter: jitter(offsets), FrequencyPPB: freq, LockedRatio: float64(locked) / float64(len(samples)), Samples: len(samples), WindowStart: samples[0].At, WindowEnd: samples[len(samples)-1].At}
	s.Score = 100
	s.Level = "EXCELLENT"
	if len(samples) < e.limits.MinSamples {
		s.Score -= 25
		s.Explanations = append(s.Explanations, Explanation{Code: "INSUFFICIENT_SAMPLES", Message: "not enough measurements", Value: float64(len(samples)), Limit: float64(e.limits.MinSamples)})
	}
	if now.Sub(s.WindowEnd) > e.limits.StaleAfter {
		s.Score = 0
		s.Level = "FAILED"
		s.Explanations = append(s.Explanations, Explanation{Code: "STALE", Message: "last measurement is stale", Value: float64(now.Sub(s.WindowEnd)), Limit: float64(e.limits.StaleAfter)})
	}
	if s.OffsetP95 > e.limits.FailedOffsetNS {
		s.Score = 0
		s.Level = "FAILED"
	} else if s.OffsetP95 > e.limits.GoodOffsetNS {
		s.Score -= 45
		s.Level = worse(s.Level, "DEGRADED")
	} else if s.OffsetP95 > e.limits.ExcellentOffsetNS {
		s.Score -= 15
		s.Level = worse(s.Level, "GOOD")
	}
	if s.Jitter > e.limits.GoodJitterNS {
		s.Score -= 25
		s.Level = worse(s.Level, "DEGRADED")
	} else if s.Jitter > e.limits.ExcellentJitterNS {
		s.Score -= 10
		s.Level = worse(s.Level, "GOOD")
	}
	if math.Abs(s.FrequencyPPB) > e.limits.MaxFrequencyPPB {
		s.Score -= 40
		s.Level = worse(s.Level, "DEGRADED")
	}
	if s.LockedRatio < .5 {
		s.Score -= 50
		s.Level = worse(s.Level, "FAILED")
	} else if s.LockedRatio < .95 {
		s.Score -= 20
		s.Level = worse(s.Level, "DEGRADED")
	}
	if s.Score < 0 {
		s.Score = 0
	}
	if len(s.Explanations) == 0 {
		s.Explanations = []Explanation{{Code: "WITHIN_LIMITS", Message: "all evaluated values are within configured thresholds"}}
	}
	return s, nil
}
func worse(a, b string) string {
	rank := map[string]int{"EXCELLENT": 0, "GOOD": 1, "DEGRADED": 2, "FAILED": 3}
	if rank[b] > rank[a] {
		return b
	}
	return a
}
func percentile(v []float64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	cp := append([]float64(nil), v...)
	sort.Float64s(cp)
	idx := p * float64(len(cp)-1)
	lo := int(idx)
	hi := lo + 1
	if hi >= len(cp) {
		return cp[lo]
	}
	fraction := idx - float64(lo)
	return cp[lo] + fraction*(cp[hi]-cp[lo])
}
func jitter(v []float64) float64 {
	if len(v) < 2 {
		return 0
	}
	var total float64
	for i := 1; i < len(v); i++ {
		total += math.Abs(v[i] - v[i-1])
	}
	return total / float64(len(v)-1)
}
func (e *Evaluator) ClockIDs() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	ids := make([]string, 0, len(e.byClock))
	for id := range e.byClock {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
func (e *Evaluator) Prune(before time.Time) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	removed := 0
	for id, samples := range e.byClock {
		keep := samples[:0]
		for _, m := range samples {
			if m.At.Before(before) {
				removed++
			} else {
				keep = append(keep, m)
			}
		}
		if len(keep) == 0 {
			delete(e.byClock, id)
		} else {
			e.byClock[id] = append([]Measurement(nil), keep...)
		}
	}
	return removed
}
