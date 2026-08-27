package domain

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrNotFound = errors.New("clock resource not found")
	ErrConflict = errors.New("resource version conflict")
	ErrInvalid  = errors.New("invalid clock resource")
)

type ClockRole string

const (
	RoleGrandmaster ClockRole = "grandmaster"
	RoleBoundary    ClockRole = "boundary"
	RoleOrdinary    ClockRole = "ordinary"
)

type PortState string

const (
	PortInitializing PortState = "INITIALIZING"
	PortListening    PortState = "LISTENING"
	PortMaster       PortState = "MASTER"
	PortSlave        PortState = "SLAVE"
	PortFaulty       PortState = "FAULTY"
)

type QualityLevel string

const (
	QualityExcellent QualityLevel = "EXCELLENT"
	QualityGood      QualityLevel = "GOOD"
	QualityDegraded  QualityLevel = "DEGRADED"
	QualityFailed    QualityLevel = "FAILED"
)

type Quality struct {
	OffsetNS     int64         `json:"offset_ns"`
	PathDelayNS  int64         `json:"path_delay_ns"`
	FrequencyPPB float64       `json:"frequency_ppb"`
	JitterNS     float64       `json:"jitter_ns"`
	Holdover     time.Duration `json:"holdover"`
	Leap         LeapState     `json:"leap"`
	Level        QualityLevel  `json:"level"`
	UpdatedAt    time.Time     `json:"updated_at"`
}
type LeapState string

const (
	LeapNone    LeapState = "NONE"
	LeapInsert  LeapState = "INSERT"
	LeapDelete  LeapState = "DELETE"
	LeapPending LeapState = "PENDING"
)

type TimeDomain struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Profile   string    `json:"profile"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type Clock struct {
	ID                     string    `json:"id"`
	DomainID               string    `json:"domain_id"`
	Name                   string    `json:"name"`
	Role                   ClockRole `json:"role"`
	Priority1              uint8     `json:"priority1"`
	Priority2              uint8     `json:"priority2"`
	ClockClass             uint8     `json:"clock_class"`
	Accuracy               uint8     `json:"accuracy"`
	Variance               uint16    `json:"variance"`
	Identity               string    `json:"identity"`
	CertificateFingerprint string    `json:"certificate_fingerprint"`
	State                  string    `json:"state"`
	Quality                Quality   `json:"quality"`
	Version                int64     `json:"version"`
	CreatedAt              time.Time `json:"created_at"`
}
type ClockPort struct {
	ID           string    `json:"id"`
	ClockID      string    `json:"clock_id"`
	Name         string    `json:"name"`
	Protocol     string    `json:"protocol"`
	State        PortState `json:"state"`
	AsCapable    bool      `json:"as_capable"`
	LastSequence uint16    `json:"last_sequence"`
	Version      int64     `json:"version"`
}
type Source struct {
	ID           string    `json:"id"`
	DomainID     string    `json:"domain_id"`
	Name         string    `json:"name"`
	Protocol     string    `json:"protocol"`
	Address      string    `json:"address"`
	Stratum      int       `json:"stratum"`
	Healthy      bool      `json:"healthy"`
	Locked       bool      `json:"locked"`
	LastSeen     time.Time `json:"last_seen"`
	FailureCount int       `json:"failure_count"`
	Quality      Quality   `json:"quality"`
}
type LeapEvent struct {
	ID          string    `json:"id"`
	DomainID    string    `json:"domain_id"`
	EffectiveAt time.Time `json:"effective_at"`
	Direction   LeapState `json:"direction"`
	Announced   bool      `json:"announced"`
}
type Intent struct {
	ID           string            `json:"id"`
	DomainID     string            `json:"domain_id"`
	Version      int64             `json:"version"`
	State        string            `json:"state"`
	LeaseUntil   time.Time         `json:"lease_until"`
	FencingToken uint64            `json:"fencing_token"`
	Batch        int               `json:"batch"`
	Config       map[string]string `json:"config"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}
type Ack struct {
	IntentID string    `json:"intent_id"`
	NodeID   string    `json:"node_id"`
	Accepted bool      `json:"accepted"`
	Message  string    `json:"message"`
	At       time.Time `json:"at"`
}
type Anomaly struct {
	ID       string    `json:"id"`
	SourceID string    `json:"source_id"`
	Kind     string    `json:"kind"`
	Severity string    `json:"severity"`
	Detail   string    `json:"detail"`
	At       time.Time `json:"at"`
}
type AuditEvent struct {
	ID           string    `json:"id"`
	Type         string    `json:"type"`
	Subject      string    `json:"subject"`
	Payload      string    `json:"payload"`
	Hash         string    `json:"hash"`
	PreviousHash string    `json:"previous_hash"`
	At           time.Time `json:"at"`
}

func (c Clock) Validate() error {
	if c.DomainID == "" || c.Identity == "" {
		return ErrInvalid
	}
	if c.Role != RoleGrandmaster && c.Role != RoleBoundary && c.Role != RoleOrdinary {
		return fmt.Errorf("%w: unknown role", ErrInvalid)
	}
	return nil
}

type ClockRegistry struct {
	mu     sync.RWMutex
	clocks map[string]Clock
}

func NewClockRegistry() *ClockRegistry { return &ClockRegistry{clocks: make(map[string]Clock)} }
func (r *ClockRegistry) Put(c Clock)   { r.mu.Lock(); defer r.mu.Unlock(); r.clocks[c.ID] = c }
func (r *ClockRegistry) Get(id string) (Clock, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.clocks[id]
	return c, ok
}
