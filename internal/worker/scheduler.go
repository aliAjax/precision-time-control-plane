package worker

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

type State string

const (
	Pending   State = "PENDING"
	Running   State = "RUNNING"
	Succeeded State = "SUCCEEDED"
	Failed    State = "FAILED"
	Cancelled State = "CANCELLED"
)

type Job struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	State       State     `json:"state"`
	Attempts    int       `json:"attempts"`
	MaxAttempts int       `json:"max_attempts"`
	NextRun     time.Time `json:"next_run"`
	LeaseUntil  time.Time `json:"lease_until"`
	Owner       string    `json:"owner"`
	LastError   string    `json:"last_error"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
type Handler func(context.Context, Job) error
type Scheduler struct {
	mu       sync.Mutex
	jobs     map[string]Job
	handlers map[string]Handler
	seq      uint64
	lease    time.Duration
	backoff  time.Duration
}

func New(lease, backoff time.Duration) *Scheduler {
	if lease <= 0 {
		lease = 30 * time.Second
	}
	if backoff <= 0 {
		backoff = time.Second
	}
	return &Scheduler{jobs: map[string]Job{}, handlers: map[string]Handler{}, lease: lease, backoff: backoff}
}
func (s *Scheduler) Register(kind string, h Handler) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind == "" || h == nil {
		return fmt.Errorf("kind and handler required")
	}
	if _, ok := s.handlers[kind]; ok {
		return fmt.Errorf("handler %s already registered", kind)
	}
	s.handlers[kind] = h
	return nil
}
func (s *Scheduler) Submit(kind string, max int, now time.Time) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handlers[kind] == nil {
		return Job{}, fmt.Errorf("handler %s not registered", kind)
	}
	if max < 1 {
		max = 3
	}
	s.seq++
	j := Job{ID: fmt.Sprintf("job-%08d", s.seq), Kind: kind, State: Pending, MaxAttempts: max, NextRun: now, CreatedAt: now, UpdatedAt: now}
	s.jobs[j.ID] = j
	return j, nil
}
func (s *Scheduler) Claim(owner string, now time.Time) (Job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0, len(s.jobs))
	for id := range s.jobs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		j := s.jobs[id]
		eligible := j.State == Pending || (j.State == Running && now.After(j.LeaseUntil))
		if eligible && !j.NextRun.After(now) {
			j.State = Running
			j.Owner = owner
			j.LeaseUntil = now.Add(s.lease)
			j.Attempts++
			j.UpdatedAt = now
			s.jobs[id] = j
			return j, true
		}
	}
	return Job{}, false
}
func (s *Scheduler) Complete(id, owner string, err error, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return fmt.Errorf("job not found")
	}
	if j.State != Running || j.Owner != owner {
		return fmt.Errorf("job lease not owned")
	}
	if now.After(j.LeaseUntil) {
		return fmt.Errorf("job lease expired")
	}
	if err == nil {
		j.State = Succeeded
		j.LastError = ""
	} else if j.Attempts >= j.MaxAttempts {
		j.State = Failed
		j.LastError = err.Error()
	} else {
		j.State = Pending
		j.LastError = err.Error()
		j.NextRun = now.Add(s.backoff * time.Duration(1<<min(j.Attempts-1, 8)))
	}
	j.Owner = ""
	j.LeaseUntil = time.Time{}
	j.UpdatedAt = now
	s.jobs[id] = j
	return nil
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func (s *Scheduler) Cancel(id string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return fmt.Errorf("job not found")
	}
	if j.State == Succeeded || j.State == Failed {
		return fmt.Errorf("terminal job cannot be cancelled")
	}
	j.State = Cancelled
	j.UpdatedAt = now
	s.jobs[id] = j
	return nil
}
func (s *Scheduler) RunOne(ctx context.Context, owner string, now time.Time) bool {
	j, ok := s.Claim(owner, now)
	if !ok {
		return false
	}
	s.mu.Lock()
	h := s.handlers[j.Kind]
	s.mu.Unlock()
	err := h(ctx, j)
	_ = s.Complete(j.ID, owner, err, time.Now())
	return true
}
func (s *Scheduler) Get(id string) (Job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	return j, ok
}
func (s *Scheduler) List() []Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, j)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}
