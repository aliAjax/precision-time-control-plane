package source_health

import "time"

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
	Window   *Window
	failures int
	Last     time.Time
	Locked   bool
}

func NewMonitor() *Monitor { return &Monitor{Window: NewWindow(30)} }
func (m *Monitor) Observe(offset float64, locked bool) {
	m.Window.Add(offset)
	m.Locked = locked
	m.Last = time.Now().UTC()
	if !locked {
		m.failures++
	} else if m.failures > 0 {
		m.failures--
	}
}
func (m *Monitor) Healthy() bool {
	return m.Locked && m.failures < 3 && time.Since(m.Last) < 30*time.Second
}
func (m *Monitor) Failures() int { return m.failures }
