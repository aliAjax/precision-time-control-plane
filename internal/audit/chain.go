package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

type Record struct {
	Sequence     uint64          `json:"sequence"`
	Type         string          `json:"type"`
	Subject      string          `json:"subject"`
	Actor        string          `json:"actor"`
	Data         json.RawMessage `json:"data"`
	PreviousHash string          `json:"previous_hash"`
	Hash         string          `json:"hash"`
	At           time.Time       `json:"at"`
}
type Chain struct {
	mu      sync.RWMutex
	records []Record
}

func New() *Chain { return &Chain{} }
func (c *Chain) Append(kind, subject, actor string, data any, at time.Time) (Record, error) {
	if kind == "" || subject == "" || actor == "" {
		return Record{}, fmt.Errorf("audit type, subject, and actor required")
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	body, err := json.Marshal(data)
	if err != nil {
		return Record{}, fmt.Errorf("marshal audit data: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	prev := ""
	if len(c.records) > 0 {
		prev = c.records[len(c.records)-1].Hash
	}
	r := Record{Sequence: uint64(len(c.records) + 1), Type: kind, Subject: subject, Actor: actor, Data: body, PreviousHash: prev, At: at.UTC()}
	r.Hash = recordHash(r)
	c.records = append(c.records, r)
	return r, nil
}
func recordHash(r Record) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%d\n%s\n%s\n%s\n%s\n%s\n%s", r.Sequence, r.Type, r.Subject, r.Actor, r.Data, r.PreviousHash, r.At.Format(time.RFC3339Nano))
	return hex.EncodeToString(h.Sum(nil))
}
func (c *Chain) Verify() error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	prev := ""
	for i, r := range c.records {
		if r.Sequence != uint64(i+1) {
			return fmt.Errorf("audit sequence discontinuity at %d", i)
		}
		if r.PreviousHash != prev {
			return fmt.Errorf("audit previous hash mismatch at %d", i)
		}
		if recordHash(r) != r.Hash {
			return fmt.Errorf("audit hash mismatch at %d", i)
		}
		prev = r.Hash
	}
	return nil
}
func (c *Chain) List(after uint64, limit int) []Record {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	out := make([]Record, 0, limit)
	for _, r := range c.records {
		if r.Sequence > after {
			out = append(out, r)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}
func (c *Chain) Head() (Record, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.records) == 0 {
		return Record{}, false
	}
	return c.records[len(c.records)-1], true
}
