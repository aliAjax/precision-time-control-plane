package domain

import (
	"fmt"
	"sync"
	"time"
)

type PortEvent string

const (
	EventInitialize     PortEvent = "INITIALIZE"
	EventReady          PortEvent = "READY"
	EventMasterSelected PortEvent = "MASTER_SELECTED"
	EventSelfSelected   PortEvent = "SELF_SELECTED"
	EventFault          PortEvent = "FAULT"
	EventReset          PortEvent = "RESET"
	EventTimeout        PortEvent = "TIMEOUT"
)

type PortTransition struct {
	From   PortState `json:"from"`
	To     PortState `json:"to"`
	Event  PortEvent `json:"event"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}
type PortMachine struct {
	mu              sync.Mutex
	ID              string
	state           PortState
	history         []PortTransition
	lastAnnounce    time.Time
	announceTimeout time.Duration
}

func NewPortMachine(id string, timeout time.Duration) *PortMachine {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &PortMachine{ID: id, state: PortInitializing, announceTimeout: timeout}
}
func (m *PortMachine) State() PortState { m.mu.Lock(); defer m.mu.Unlock(); return m.state }
func (m *PortMachine) Apply(event PortEvent, reason string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next, ok := portTransition(m.state, event)
	if !ok {
		return fmt.Errorf("event %s invalid in state %s", event, m.state)
	}
	m.history = append(m.history, PortTransition{From: m.state, To: next, Event: event, Reason: reason, At: at})
	m.state = next
	if event == EventMasterSelected {
		m.lastAnnounce = at
	}
	return nil
}
func portTransition(from PortState, event PortEvent) (PortState, bool) {
	if event == EventFault {
		return PortFaulty, true
	}
	if event == EventReset {
		return PortInitializing, true
	}
	switch from {
	case PortInitializing:
		if event == EventReady {
			return PortListening, true
		}
	case PortListening:
		if event == EventMasterSelected {
			return PortSlave, true
		}
		if event == EventSelfSelected {
			return PortMaster, true
		}
	case PortMaster:
		if event == EventMasterSelected {
			return PortSlave, true
		}
		if event == EventTimeout {
			return PortMaster, true
		}
	case PortSlave:
		if event == EventMasterSelected {
			return PortSlave, true
		}
		if event == EventTimeout {
			return PortListening, true
		}
	case PortFaulty:
		if event == EventInitialize {
			return PortInitializing, true
		}
	}
	return from, false
}
func (m *PortMachine) CheckTimeout(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != PortSlave || m.lastAnnounce.IsZero() || now.Sub(m.lastAnnounce) <= m.announceTimeout {
		return false
	}
	m.history = append(m.history, PortTransition{From: m.state, To: PortListening, Event: EventTimeout, Reason: "announce receipt timeout", At: now})
	m.state = PortListening
	return true
}
func (m *PortMachine) History() []PortTransition {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]PortTransition(nil), m.history...)
}
