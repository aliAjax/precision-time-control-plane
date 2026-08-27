package ptp_wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

const HeaderLen = 34

type MessageType uint8

const (
	Sync      MessageType = 0x0
	DelayReq  MessageType = 0x1
	FollowUp  MessageType = 0x8
	DelayResp MessageType = 0x9
	Announce  MessageType = 0xb
)

type Header struct {
	Type          MessageType
	Version       uint8
	MessageLength uint16
	Domain        uint8
	Flags         uint16
	Correction    int64
	SourceClock   [8]byte
	SourcePort    uint16
	Sequence      uint16
	Control       uint8
	LogInterval   int8
}
type Timestamp struct {
	Seconds     uint64
	Nanoseconds uint32
}

func (t Timestamp) Duration() time.Duration {
	return time.Duration(t.Seconds)*time.Second + time.Duration(t.Nanoseconds)
}
func put48(b []byte, v uint64) {
	b[0] = byte(v >> 40)
	b[1] = byte(v >> 32)
	b[2] = byte(v >> 24)
	b[3] = byte(v >> 16)
	b[4] = byte(v >> 8)
	b[5] = byte(v)
}
func get48(b []byte) uint64 {
	return uint64(b[0])<<40 | uint64(b[1])<<32 | uint64(b[2])<<24 | uint64(b[3])<<16 | uint64(b[4])<<8 | uint64(b[5])
}
func EncodeTimestamp(t Timestamp) []byte {
	b := make([]byte, 10)
	put48(b, t.Seconds)
	binary.BigEndian.PutUint32(b[6:], t.Nanoseconds)
	return b
}
func DecodeTimestamp(b []byte) (Timestamp, error) {
	if len(b) < 10 {
		return Timestamp{}, fmt.Errorf("timestamp requires 10 bytes")
	}
	return Timestamp{Seconds: get48(b[:6]), Nanoseconds: binary.BigEndian.Uint32(b[6:10])}, nil
}

type TLV struct {
	Type  uint16
	Value []byte
}

var ErrMalformedTLV = errors.New("malformed PTP TLV")

type tlvDecoder interface {
	DecodeTLVs([]byte) ([]TLV, error)
}

type standardTLVDecoder struct {
	maxValue int
}

var defaultTLVDecoder tlvDecoder = &standardTLVDecoder{maxValue: 4096}

func (t TLV) Encode() []byte {
	b := make([]byte, 4+len(t.Value))
	binary.BigEndian.PutUint16(b, t.Type)
	binary.BigEndian.PutUint16(b[2:], uint16(len(t.Value)))
	copy(b[4:], t.Value)
	return b
}
func ParseTLVs(data []byte) ([]TLV, error) {
	if defaultTLVDecoder == nil {
		return nil, fmt.Errorf("PTP TLV decoder unavailable: %w", ErrMalformedTLV)
	}
	return defaultTLVDecoder.DecodeTLVs(data)
}

func (d *standardTLVDecoder) DecodeTLVs(data []byte) ([]TLV, error) {
	if d.maxValue <= 0 {
		return nil, fmt.Errorf("PTP TLV decoder configuration: %w", ErrMalformedTLV)
	}
	var out []TLV
	for len(data) > 0 {
		if len(data) < 4 {
			return nil, fmt.Errorf("truncated TLV header: %w", ErrMalformedTLV)
		}
		n := int(binary.BigEndian.Uint16(data[2:]))
		if n > d.maxValue || n > len(data)-4 {
			return nil, fmt.Errorf("TLV length %d exceeds packet: %w", n, ErrMalformedTLV)
		}
		out = append(out, TLV{Type: binary.BigEndian.Uint16(data), Value: append([]byte(nil), data[4:4+n]...)})
		data = data[4+n:]
	}
	return out, nil
}
func (h Header) Encode(payload []byte) ([]byte, error) {
	if h.Version != 2 {
		return nil, fmt.Errorf("unsupported PTP version %d", h.Version)
	}
	if len(payload)+HeaderLen > 65535 {
		return nil, fmt.Errorf("packet too large")
	}
	b := make([]byte, HeaderLen+len(payload))
	b[0] = byte(h.Type) & 0x0f
	b[1] = h.Version & 0x0f
	binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
	b[4] = h.Domain
	binary.BigEndian.PutUint16(b[6:], h.Flags)
	binary.BigEndian.PutUint64(b[8:], uint64(h.Correction))
	copy(b[20:28], h.SourceClock[:])
	binary.BigEndian.PutUint16(b[28:], h.SourcePort)
	binary.BigEndian.PutUint16(b[30:], h.Sequence)
	b[32] = h.Control
	b[33] = byte(h.LogInterval)
	copy(b[34:], payload)
	return b, nil
}
func Decode(data []byte) (Header, []byte, error) {
	if len(data) < HeaderLen {
		return Header{}, nil, fmt.Errorf("PTP packet shorter than header")
	}
	l := int(binary.BigEndian.Uint16(data[2:]))
	if l < HeaderLen || l > len(data) {
		return Header{}, nil, fmt.Errorf("invalid PTP message length %d", l)
	}
	h := Header{Type: MessageType(data[0] & 0x0f), Version: data[1] & 0x0f, MessageLength: uint16(l), Domain: data[4], Flags: binary.BigEndian.Uint16(data[6:]), Correction: int64(binary.BigEndian.Uint64(data[8:])), SourcePort: binary.BigEndian.Uint16(data[28:]), Sequence: binary.BigEndian.Uint16(data[30:]), Control: data[32], LogInterval: int8(data[33])}
	copy(h.SourceClock[:], data[20:28])
	return h, data[HeaderLen:l], nil
}
func ValidateMessage(h Header) error {
	if h.Version != 2 {
		return fmt.Errorf("PTP v%d is not supported", h.Version)
	}
	switch h.Type {
	case Sync, DelayReq, FollowUp, DelayResp, Announce:
	default:
		return fmt.Errorf("unsupported PTP message type %d", h.Type)
	}
	return nil
}
