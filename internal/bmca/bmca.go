package bmca

import "sort"

type Announce struct {
	Identity  string
	Priority1 uint8
	Class     uint8
	Accuracy  uint8
	Variance  uint16
	Priority2 uint8
	Steps     uint16
	Port      uint16
}

func Better(a, b Announce) bool {
	va := []uint64{uint64(a.Priority1), uint64(a.Class), uint64(a.Accuracy), uint64(a.Variance), uint64(a.Priority2), uint64(a.Steps), uint64(a.Port)}
	vb := []uint64{uint64(b.Priority1), uint64(b.Class), uint64(b.Accuracy), uint64(b.Variance), uint64(b.Priority2), uint64(b.Steps), uint64(b.Port)}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] < vb[i]
		}
	}
	return a.Identity < b.Identity
}
func Select(candidates []Announce) (Announce, bool) {
	if len(candidates) == 0 {
		return Announce{}, false
	}
	cp := append([]Announce(nil), candidates...)
	sort.SliceStable(cp, func(i, j int) bool { return Better(cp[i], cp[j]) })
	return cp[0], true
}

type PortState string

const (
	Init      PortState = "INITIALIZING"
	Listening PortState = "LISTENING"
	Master    PortState = "MASTER"
	Slave     PortState = "SLAVE"
	Faulty    PortState = "FAULTY"
)

type StateMachine struct {
	State      PortState
	LastChange int64
}

var allowedTransitions = map[PortState]map[PortState]bool{
	Init:      {Listening: true, Faulty: true},
	Listening: {Master: true, Slave: true, Faulty: true},
	Master:    {Listening: true, Faulty: true},
	Slave:     {Listening: true, Faulty: true},
	Faulty:    {Init: true, Listening: true},
}

func (m *StateMachine) Transition(next PortState, now int64) bool {
	if next == m.State {
		return true
	}
	validNext, known := allowedTransitions[m.State]
	if !known || !validNext[next] {
		return false
	}
	m.State = next
	m.LastChange = now
	return true
}
