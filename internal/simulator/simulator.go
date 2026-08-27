package simulator

import (
	"container/heap"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"time"

	"example.com/precision-time-control-plane/internal/leap"
)

type Clock struct {
	ID           string
	OffsetNS     int64
	FrequencyPPB float64
	WanderPPB    float64
	Locked       bool
	Leap         int
	last         time.Duration
}

func (c *Clock) Read(at time.Duration) int64 {
	elapsed := at - c.last
	c.OffsetNS += int64(float64(elapsed.Nanoseconds()) * c.FrequencyPPB / 1e9)
	c.last = at
	return at.Nanoseconds() + c.OffsetNS
}
func (c *Clock) Step(ns int64) { c.OffsetNS += ns }
func (c *Clock) Slew(ppb float64) {
	if ppb > 500000 {
		ppb = 500000
	}
	if ppb < -500000 {
		ppb = -500000
	}
	c.FrequencyPPB = ppb
}

type Link struct {
	From, To  string
	BaseDelay time.Duration
	Jitter    time.Duration
	Loss      float64
	Duplicate float64
	Reorder   time.Duration
}
type Packet struct {
	ID                uint64
	From, To          string
	Kind              string
	Sequence          uint16
	SentAt, DeliverAt time.Duration
	Payload           []byte
}
type eventHeap []Packet

func (h eventHeap) Len() int { return len(h) }
func (h eventHeap) Less(i, j int) bool {
	if h[i].DeliverAt == h[j].DeliverAt {
		return h[i].ID < h[j].ID
	}
	return h[i].DeliverAt < h[j].DeliverAt
}
func (h eventHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *eventHeap) Push(x any)   { *h = append(*h, x.(Packet)) }
func (h *eventHeap) Pop() any     { old := *h; n := len(old); x := old[n-1]; *h = old[:n-1]; return x }

type Fault struct {
	At      time.Duration
	Type    string
	Target  string
	Value   float64
	Applied bool
}
type Trace struct {
	At      time.Duration `json:"at"`
	Type    string        `json:"type"`
	Subject string        `json:"subject"`
	Detail  string        `json:"detail"`
}
type Simulator struct {
	mu     sync.Mutex
	Now    time.Duration
	Seed   int64
	rng    *rand.Rand
	clocks map[string]*Clock
	links  map[string]Link
	queue  eventHeap
	faults []Fault
	trace  []Trace
	next   uint64
}

func New(seed int64) *Simulator {
	s := &Simulator{Seed: seed, rng: rand.New(rand.NewSource(seed)), clocks: map[string]*Clock{}, links: map[string]Link{}}
	heap.Init(&s.queue)
	return s
}
func key(a, b string) string { return a + "\x00" + b }
func (s *Simulator) AddClock(c Clock) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.ID == "" {
		return fmt.Errorf("clock ID required")
	}
	if _, ok := s.clocks[c.ID]; ok {
		return fmt.Errorf("clock %s exists", c.ID)
	}
	cp := c
	s.clocks[c.ID] = &cp
	return nil
}
func (s *Simulator) AddLink(l Link) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clocks[l.From] == nil || s.clocks[l.To] == nil {
		return fmt.Errorf("link endpoint missing")
	}
	if l.Loss < 0 || l.Loss > 1 || l.Duplicate < 0 || l.Duplicate > 1 {
		return fmt.Errorf("probabilities must be in [0,1]")
	}
	s.links[key(l.From, l.To)] = l
	return nil
}
func (s *Simulator) AddFault(f Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = append(s.faults, f)
	sort.SliceStable(s.faults, func(i, j int) bool { return s.faults[i].At < s.faults[j].At })
}
func (s *Simulator) ApplyLeap(event leap.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	clock := s.clocks[event.DomainID]
	if event.Direction == leap.Insert {
		clock.Leap = 1
	} else {
		clock.Leap = -1
	}
	return nil
}
func (s *Simulator) CancelLeap(event leap.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	clock := s.clocks[event.DomainID]
	clock.Leap = 0
	return nil
}
func (s *Simulator) Send(p Packet) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.links[key(p.From, p.To)]
	if !ok {
		return fmt.Errorf("link unavailable")
	}
	s.next++
	p.ID = s.next
	p.SentAt = s.Now
	if s.rng.Float64() < l.Loss {
		s.trace = append(s.trace, Trace{At: s.Now, Type: "drop", Subject: fmt.Sprint(p.ID), Detail: p.Kind})
		return nil
	}
	jitter := time.Duration(0)
	if l.Jitter > 0 {
		jitter = time.Duration(s.rng.Int63n(int64(l.Jitter)*2+1)) - l.Jitter
	}
	p.DeliverAt = s.Now + l.BaseDelay + jitter
	if l.Reorder > 0 && s.rng.Intn(10) == 0 {
		p.DeliverAt += l.Reorder
	}
	p.Payload = append([]byte(nil), p.Payload...)
	heap.Push(&s.queue, p)
	s.trace = append(s.trace, Trace{At: s.Now, Type: "send", Subject: fmt.Sprint(p.ID), Detail: p.Kind})
	if s.rng.Float64() < l.Duplicate {
		dup := p
		s.next++
		dup.ID = s.next
		dup.DeliverAt++
		heap.Push(&s.queue, dup)
	}
	return nil
}
func (s *Simulator) Advance(to time.Duration) []Packet {
	s.mu.Lock()
	defer s.mu.Unlock()
	if to < s.Now {
		return nil
	}
	for i := range s.faults {
		f := &s.faults[i]
		if !f.Applied && f.At <= to {
			s.applyFault(f)
			f.Applied = true
		}
	}
	var delivered []Packet
	for s.queue.Len() > 0 && s.queue[0].DeliverAt <= to {
		p := heap.Pop(&s.queue).(Packet)
		delivered = append(delivered, p)
		s.trace = append(s.trace, Trace{At: p.DeliverAt, Type: "deliver", Subject: fmt.Sprint(p.ID), Detail: p.Kind})
	}
	s.Now = to
	return delivered
}
func (s *Simulator) applyFault(f *Fault) {
	c := s.clocks[f.Target]
	switch f.Type {
	case "gps_unlock":
		if c != nil {
			c.Locked = false
		}
	case "clock_step":
		if c != nil {
			c.Step(int64(f.Value))
		}
	case "frequency":
		if c != nil {
			c.FrequencyPPB = f.Value
		}
	case "leap":
		if c != nil {
			c.Leap = int(f.Value)
		}
	case "link_down":
		for k, l := range s.links {
			if l.From == f.Target || l.To == f.Target {
				l.Loss = 1
				s.links[k] = l
			}
		}
	}
	s.trace = append(s.trace, Trace{At: f.At, Type: "fault", Subject: f.Target, Detail: f.Type})
}
func (s *Simulator) Trace() []Trace {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Trace(nil), s.trace...)
}
func (s *Simulator) Digest() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := sha256.New()
	for _, t := range s.trace {
		_, _ = fmt.Fprintf(h, "%d|%s|%s|%s\n", t.At, t.Type, t.Subject, t.Detail)
	}
	return hex.EncodeToString(h.Sum(nil))
}
