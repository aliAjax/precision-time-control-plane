package servo

import "math"

type Sample struct {
	OffsetNS float64
	DelayNS  float64
	At       int64
}
type Controller struct {
	Kp, Ki       float64
	Integral     float64
	FrequencyPPB float64
	LastOffset   float64
	Jitter       float64
	HoldoverNS   int64
}

func New() *Controller { return &Controller{Kp: .7, Ki: .05} }
func (c *Controller) Update(s Sample) (float64, string) {
	if math.IsNaN(s.OffsetNS) || math.IsInf(s.OffsetNS, 0) {
		return c.FrequencyPPB, "FAILED"
	}
	c.Integral += s.OffsetNS * c.Ki
	if c.Integral > 500000 {
		c.Integral = 500000
	}
	if c.Integral < -500000 {
		c.Integral = -500000
	}
	c.FrequencyPPB = -(c.Kp*s.OffsetNS + c.Integral)
	delta := s.OffsetNS - c.LastOffset
	c.Jitter = .9*c.Jitter + .1*math.Abs(delta)
	c.LastOffset = s.OffsetNS
	c.HoldoverNS = 0
	return c.FrequencyPPB, c.Level()
}
func (c *Controller) Holdover(elapsedNS int64) string { c.HoldoverNS = elapsedNS; return c.Level() }
func (c *Controller) Level() string {
	a := math.Abs(c.LastOffset)
	if c.HoldoverNS > 3600e9 || a > 10e6 {
		return "FAILED"
	}
	if c.HoldoverNS > 60e9 || a > 1e6 || c.Jitter > 1e5 {
		return "DEGRADED"
	}
	if a > 1e4 || c.Jitter > 1e3 {
		return "GOOD"
	}
	return "EXCELLENT"
}
func Median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	cp := append([]float64(nil), values...)
	for i := 1; i < len(cp); i++ {
		x := cp[i]
		j := i - 1
		for j >= 0 && cp[j] > x {
			cp[j+1] = cp[j]
			j--
		}
		cp[j+1] = x
	}
	if len(cp)%2 == 1 {
		return cp[len(cp)/2]
	}
	return (cp[len(cp)/2-1] + cp[len(cp)/2]) / 2
}
