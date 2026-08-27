package application

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"example.com/precision-time-control-plane/internal/domain"
	"example.com/precision-time-control-plane/internal/repository"
	"example.com/precision-time-control-plane/internal/servo"
	"fmt"
	"time"
)

type Service struct {
	Store *repository.Store
	servo *servo.Controller
}

func New(s *repository.Store) *Service { return &Service{Store: s, servo: servo.New()} }
func (s *Service) Seed() {
	if len(s.Store.ListDomains()) == 0 {
		s.Store.CreateDomain(domain.TimeDomain{Name: "default", Profile: "IEEE1588-2008"})
	}
}
func (s *Service) CreateDomain(d domain.TimeDomain) (domain.TimeDomain, error) {
	if d.Name == "" {
		return d, fmt.Errorf("name is required")
	}
	return s.Store.CreateDomain(d), nil
}
func (s *Service) RegisterClock(c domain.Clock) (domain.Clock, error) {
	if err := c.Validate(); err != nil {
		return c, err
	}
	return s.Store.PutClock(c), nil
}
func (s *Service) RegisterPort(p domain.ClockPort) (domain.ClockPort, error) {
	if p.Protocol != "ptp" && p.Protocol != "ntp" {
		return p, fmt.Errorf("protocol must be ptp or ntp")
	}
	return s.Store.PutPort(p), nil
}
func (s *Service) RegisterSource(x domain.Source) (domain.Source, error) {
	if x.Protocol != "ptp" && x.Protocol != "ntp" && x.Protocol != "gps" {
		return x, fmt.Errorf("unsupported source protocol")
	}
	x.LastSeen = time.Now().UTC()
	return s.Store.PutSource(x), nil
}
func (s *Service) AddLeap(x domain.LeapEvent) (domain.LeapEvent, error) {
	if x.Direction != domain.LeapInsert && x.Direction != domain.LeapDelete {
		return x, fmt.Errorf("direction must be INSERT or DELETE")
	}
	return s.Store.PutLeap(x), nil
}
func (s *Service) Snapshot(offset, delay float64) (domain.Quality, error) {
	freq, level := s.servo.Update(servo.Sample{OffsetNS: offset, DelayNS: delay, At: time.Now().UnixNano()})
	q := domain.Quality{OffsetNS: int64(offset), PathDelayNS: int64(delay), FrequencyPPB: freq, JitterNS: s.servo.Jitter, Level: domain.QualityLevel(level), UpdatedAt: time.Now().UTC()}
	return q, nil
}
func (s *Service) CreateIntent(i domain.Intent) (domain.Intent, error) {
	if i.DomainID == "" {
		return i, fmt.Errorf("domain_id is required")
	}
	i.State = "DRAFT"
	i.LeaseUntil = time.Now().Add(5 * time.Minute)
	i.FencingToken = uint64(time.Now().UnixNano())
	return s.Store.PutIntent(i), nil
}
func (s *Service) PublishIntent(id string) (domain.Intent, error) {
	i, ok := s.Store.GetIntent(id)
	if !ok {
		return i, domain.ErrNotFound
	}
	if time.Now().After(i.LeaseUntil) {
		return i, fmt.Errorf("intent lease expired")
	}
	i.State = "PUBLISHED"
	i.Version++
	return s.Store.PutIntent(i), nil
}
func (s *Service) AckIntent(a domain.Ack) error {
	if a.IntentID == "" || a.NodeID == "" {
		return fmt.Errorf("intent_id and node_id required")
	}
	a.At = time.Now().UTC()
	s.Store.AddAck(a)
	return nil
}
func (s *Service) Audit(kind, subject any) {
	b, _ := json.Marshal(subject)
	prev := ""
	events := s.Store.ListAudit()
	if len(events) > 0 {
		prev = events[len(events)-1].Hash
	}
	sum := sha256.Sum256(append([]byte(prev), b...))
	s.Store.AddAudit(domain.AuditEvent{ID: fmt.Sprintf("audit-%d", time.Now().UnixNano()), Type: fmt.Sprint(kind), Subject: fmt.Sprint(subject), Payload: string(b), PreviousHash: prev, Hash: hex.EncodeToString(sum[:]), At: time.Now().UTC()})
}
