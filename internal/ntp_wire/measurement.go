package ntp_wire

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

var (
	ErrTimestampMissing     = errors.New("NTP timestamps are incomplete")
	ErrNegativeNetworkDelay = errors.New("negative NTP network delay")
	ErrUnknownKissCode      = errors.New("unknown NTP kiss code")
)

type Measurement struct {
	Offset  time.Duration
	Delay   time.Duration
	Server  time.Time
	Stratum uint8
	Leap    uint8
}

func Calculate(t1, t2, t3, t4 time.Time) (Measurement, error) {
	if t1.IsZero() || t2.IsZero() || t3.IsZero() || t4.IsZero() {
		return Measurement{}, fmt.Errorf("calculate four-timestamp exchange: %v", ErrTimestampMissing)
	}
	delay := t4.Sub(t1) - t3.Sub(t2)
	offset := (t2.Sub(t1) + t3.Sub(t4)) / 2
	if delay < 0 {
		return Measurement{}, fmt.Errorf("calculate four-timestamp exchange with delay %s: %v", delay, ErrNegativeNetworkDelay)
	}
	return Measurement{Offset: offset, Delay: delay, Server: t3}, nil
}

type KoDAction string

const (
	KoDBackoff KoDAction = "BACKOFF"
	KoDStop    KoDAction = "STOP"
	KoDReview  KoDAction = "REVIEW"
)

func HandleKiss(code string) (KoDAction, time.Duration, error) {
	switch code {
	case "RATE":
		return KoDBackoff, time.Minute, nil
	case "DENY", "RSTR":
		return KoDStop, 0, nil
	case "INIT", "STEP":
		return KoDReview, 5 * time.Second, nil
	default:
		return KoDReview, 0, fmt.Errorf("handle NTP kiss code %q: %v", code, ErrUnknownKissCode)
	}
}
func ValidateExtensions(b []byte, max int) error {
	if max <= 0 {
		max = 4096
	}
	if len(b) > max {
		return fmt.Errorf("extension data exceeds %d bytes", max)
	}
	for len(b) > 0 {
		if len(b) < 4 {
			return fmt.Errorf("truncated NTP extension header")
		}
		length := int(binary.BigEndian.Uint16(b[2:]))
		if length < 4 || length%4 != 0 || length > len(b) {
			return fmt.Errorf("invalid extension length %d", length)
		}
		b = b[length:]
	}
	return nil
}
func Sign(packet, key []byte) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write(packet)
	return h.Sum(nil)
}
func Verify(packet, key, tag []byte) bool { return hmac.Equal(Sign(packet, key), tag) }

type EraResolver struct{ Pivot time.Time }

func (e EraResolver) Resolve(seconds uint32) time.Time {
	pivot := e.Pivot
	if pivot.IsZero() {
		pivot = time.Now().UTC()
	}
	base := int64(seconds) - 2208988800
	best := time.Unix(base, 0).UTC()
	era := int64(1) << 32
	for best.Before(pivot.AddDate(-68, 0, 0)) {
		best = best.Add(time.Duration(era) * time.Second)
	}
	for best.After(pivot.AddDate(68, 0, 0)) {
		best = best.Add(-time.Duration(era) * time.Second)
	}
	return best
}
