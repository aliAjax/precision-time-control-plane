package source_health

import (
	"context"
	"time"
)

type Window struct {
	samples []float64
	max     int
}

func NewWindow(max int) *Window {
	if max < 1 {
		max = 20
	}
	return &Window{max: max}
}
func (w *Window) Add(v float64) {
	if len(w.samples) >= w.max {
		w.samples = w.samples[1:]
	}
	w.samples = append(w.samples, v)
}
func (w *Window) Values() []float64 { return append([]float64(nil), w.samples...) }
func (w *Window) Mean() float64 {
	if len(w.samples) == 0 {
		return 0
	}
	var s float64
	for _, v := range w.samples {
		s += v
	}
	return s / float64(len(w.samples))
}
func (w *Window) Jitter() float64 {
	if len(w.samples) < 2 {
		return 0
	}
	var s float64
	for i := 1; i < len(w.samples); i++ {
		d := w.samples[i] - w.samples[i-1]
		if d < 0 {
			d = -d
		}
		s += d
	}
	return s / float64(len(w.samples)-1)
}

type Monitor struct {
	Window         *Window
	failures       int
	Last           time.Time
	Locked         bool
	ttl            time.Duration
	now            func() time.Time
	observationCtx context.Context
	deadline       time.Time
}

func NewMonitor() *Monitor { return NewMonitorWithTTL(30 * time.Second) }
func NewMonitorWithTTL(ttl time.Duration) *Monitor {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	return &Monitor{Window: NewWindow(30), ttl: ttl, now: time.Now}
}
func (m *Monitor) Observe(offset float64, locked bool) {
	m.ObserveContext(context.Background(), offset, locked)
}
func (m *Monitor) ObserveContext(ctx context.Context, offset float64, locked bool) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	now := m.now().UTC()
	m.Window.Add(offset)
	m.Locked = locked
	m.Last = now
	m.observationCtx = ctx
	if deadline, ok := ctx.Deadline(); ok {
		m.deadline = deadline
	}
	if !locked {
		m.failures++
	} else if m.failures > 0 {
		m.failures--
	}
	return true
}
func (m *Monitor) Healthy() bool {
	return m.HealthyAt(m.now().UTC())
}
func (m *Monitor) HealthyAt(now time.Time) bool {
	fresh := m.deadline.IsZero() || now.Before(m.deadline)
	return m.Locked && m.failures < 3 && fresh
}
func (m *Monitor) Failures() int { return m.failures }
