package ptp_wire

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var ErrFollowUpTLV = errors.New("follow_up TLV payload is invalid")

var followUpDecoder tlvDecoder = (*standardTLVDecoder)(nil)

type SyncBody struct{ Origin Timestamp }

func DecodeSync(b []byte) (SyncBody, error) {
	t, e := DecodeTimestamp(b)
	return SyncBody{Origin: t}, e
}
func (s SyncBody) Encode() []byte { return EncodeTimestamp(s.Origin) }

type FollowUpBody struct {
	PreciseOrigin Timestamp
	TLVs          []TLV
}

func DecodeFollowUp(b []byte) (FollowUpBody, error) {
	if len(b) < 10 {
		return FollowUpBody{}, fmt.Errorf("follow_up body truncated")
	}
	t, e := DecodeTimestamp(b)
	if e != nil {
		return FollowUpBody{}, e
	}
	tlvs, e := decodeFollowUpTLVs(b[10:])
	return FollowUpBody{PreciseOrigin: t, TLVs: tlvs}, e
}

func decodeFollowUpTLVs(data []byte) ([]TLV, error) {
	if followUpDecoder == nil {
		return nil, fmt.Errorf("follow_up decoder unavailable: %v", ErrFollowUpTLV)
	}
	tlvs, err := followUpDecoder.DecodeTLVs(data)
	if err != nil {
		return nil, fmt.Errorf("decode follow_up extension: %v: %v", ErrFollowUpTLV, err)
	}
	return tlvs, nil
}
func (f FollowUpBody) Encode() []byte {
	b := EncodeTimestamp(f.PreciseOrigin)
	for _, t := range f.TLVs {
		b = append(b, t.Encode()...)
	}
	return b
}

type DelayReqBody struct{ Origin Timestamp }

func DecodeDelayReq(b []byte) (DelayReqBody, error) {
	t, e := DecodeTimestamp(b)
	return DelayReqBody{Origin: t}, e
}
func (d DelayReqBody) Encode() []byte { return EncodeTimestamp(d.Origin) }

type PortIdentity struct {
	Clock [8]byte
	Port  uint16
}

func (p PortIdentity) Encode() []byte {
	b := make([]byte, 10)
	copy(b, p.Clock[:])
	binary.BigEndian.PutUint16(b[8:], p.Port)
	return b
}
func DecodePortIdentity(b []byte) (PortIdentity, error) {
	if len(b) < 10 {
		return PortIdentity{}, fmt.Errorf("port identity truncated")
	}
	var p PortIdentity
	copy(p.Clock[:], b[:8])
	p.Port = binary.BigEndian.Uint16(b[8:])
	return p, nil
}

type DelayRespBody struct {
	Receive   Timestamp
	Requester PortIdentity
	TLVs      []TLV
}

func DecodeDelayResp(b []byte) (DelayRespBody, error) {
	if len(b) < 20 {
		return DelayRespBody{}, fmt.Errorf("delay_resp body truncated")
	}
	t, e := DecodeTimestamp(b)
	if e != nil {
		return DelayRespBody{}, e
	}
	p, e := DecodePortIdentity(b[10:])
	if e != nil {
		return DelayRespBody{}, e
	}
	tlvs, e := ParseTLVs(b[20:])
	return DelayRespBody{Receive: t, Requester: p, TLVs: tlvs}, e
}
func (d DelayRespBody) Encode() []byte {
	b := EncodeTimestamp(d.Receive)
	b = append(b, d.Requester.Encode()...)
	for _, t := range d.TLVs {
		b = append(b, t.Encode()...)
	}
	return b
}

type ClockQuality struct {
	Class    uint8
	Accuracy uint8
	Variance uint16
}
type AnnounceBody struct {
	Origin              Timestamp
	CurrentUTCOffset    int16
	Priority1           uint8
	Quality             ClockQuality
	Priority2           uint8
	GrandmasterIdentity [8]byte
	StepsRemoved        uint16
	TimeSource          uint8
	TLVs                []TLV
}

func DecodeAnnounce(b []byte) (AnnounceBody, error) {
	if len(b) < 30 {
		return AnnounceBody{}, fmt.Errorf("announce body truncated: %d", len(b))
	}
	t, e := DecodeTimestamp(b)
	if e != nil {
		return AnnounceBody{}, e
	}
	a := AnnounceBody{Origin: t, CurrentUTCOffset: int16(binary.BigEndian.Uint16(b[10:])), Priority1: b[13], Quality: ClockQuality{Class: b[14], Accuracy: b[15], Variance: binary.BigEndian.Uint16(b[16:])}, Priority2: b[18], StepsRemoved: binary.BigEndian.Uint16(b[27:]), TimeSource: b[29]}
	copy(a.GrandmasterIdentity[:], b[19:27])
	a.TLVs, e = ParseTLVs(b[30:])
	return a, e
}
func (a AnnounceBody) Encode() []byte {
	b := make([]byte, 30)
	copy(b, EncodeTimestamp(a.Origin))
	binary.BigEndian.PutUint16(b[10:], uint16(a.CurrentUTCOffset))
	b[13] = a.Priority1
	b[14] = a.Quality.Class
	b[15] = a.Quality.Accuracy
	binary.BigEndian.PutUint16(b[16:], a.Quality.Variance)
	b[18] = a.Priority2
	copy(b[19:27], a.GrandmasterIdentity[:])
	binary.BigEndian.PutUint16(b[27:], a.StepsRemoved)
	b[29] = a.TimeSource
	for _, t := range a.TLVs {
		b = append(b, t.Encode()...)
	}
	return b
}

type SequenceTracker struct {
	initialized bool
	last        uint16
	wraps       uint64
	duplicates  uint64
	reordered   uint64
}

func (s *SequenceTracker) Observe(v uint16) string {
	if !s.initialized {
		s.initialized = true
		s.last = v
		return "new"
	}
	if v == s.last {
		s.duplicates++
		return "duplicate"
	}
	forward := uint16(v - s.last)
	if forward < 32768 {
		if v < s.last {
			s.wraps++
		}
		s.last = v
		return "new"
	}
	s.reordered++
	return "reordered"
}
func (s SequenceTracker) Wraps() uint64       { return s.wraps }
func (s SequenceTracker) Duplicates() uint64  { return s.duplicates }
func (s SequenceTracker) Reordered() uint64   { return s.reordered }
func CorrectionNanoseconds(raw int64) float64 { return float64(raw) / 65536.0 }
func FromCorrectionNanoseconds(ns float64) (int64, error) {
	if ns > float64(^uint64(0)>>1)/65536 || ns < -float64(^uint64(0)>>1)/65536 {
		return 0, fmt.Errorf("correction out of range")
	}
	return int64(ns * 65536), nil
}
