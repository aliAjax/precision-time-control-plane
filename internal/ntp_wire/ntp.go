package ntp_wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

var (
	ErrInvalidClientMode = errors.New("invalid NTP client mode")
	ErrInvalidStratum    = errors.New("invalid NTP stratum")
	ErrUnsupportedVersion = errors.New("unsupported NTP version")
)

const PacketLen = 48

type Packet struct {
	Leap                                    uint8
	Version                                 uint8
	Mode                                    uint8
	Stratum                                 uint8
	Poll                                    int8
	Precision                               int8
	RootDelay                               int32
	RootDispersion                          uint32
	ReferenceID                             uint32
	Reference, Originate, Receive, Transmit uint64
	Extensions                              []byte
	KissCode                                string
}

func Decode(b []byte) (Packet, error) {
	if len(b) < PacketLen {
		return Packet{}, fmt.Errorf("NTP packet requires 48 bytes")
	}
	p := Packet{Leap: b[0] >> 6, Version: (b[0] >> 3) & 7, Mode: b[0] & 7, Stratum: b[1], Poll: int8(b[2]), Precision: int8(b[3]), RootDelay: int32(binary.BigEndian.Uint32(b[4:])), RootDispersion: binary.BigEndian.Uint32(b[8:]), ReferenceID: binary.BigEndian.Uint32(b[12:]), Reference: binary.BigEndian.Uint64(b[16:]), Originate: binary.BigEndian.Uint64(b[24:]), Receive: binary.BigEndian.Uint64(b[32:]), Transmit: binary.BigEndian.Uint64(b[40:])}
	if p.Version < 3 || p.Version > 4 {
		return Packet{}, fmt.Errorf("decode NTP version %d: %v", p.Version, ErrUnsupportedVersion)
	}
	if p.Stratum == 0 {
		p.KissCode = string(b[12:16])
	}
	p.Extensions = append([]byte(nil), b[48:]...)
	return p, nil
}
func (p Packet) Encode() ([]byte, error) {
	if p.Version < 3 || p.Version > 4 {
		return nil, fmt.Errorf("encode NTP version %d: %v", p.Version, ErrUnsupportedVersion)
	}
	b := make([]byte, 48+len(p.Extensions))
	b[0] = (p.Leap << 6) | (p.Version << 3) | (p.Mode & 7)
	b[1] = p.Stratum
	b[2] = byte(p.Poll)
	b[3] = byte(p.Precision)
	binary.BigEndian.PutUint32(b[4:], uint32(p.RootDelay))
	binary.BigEndian.PutUint32(b[8:], p.RootDispersion)
	binary.BigEndian.PutUint32(b[12:], p.ReferenceID)
	binary.BigEndian.PutUint64(b[16:], p.Reference)
	binary.BigEndian.PutUint64(b[24:], p.Originate)
	binary.BigEndian.PutUint64(b[32:], p.Receive)
	binary.BigEndian.PutUint64(b[40:], p.Transmit)
	copy(b[48:], p.Extensions)
	return b, nil
}
func (p Packet) ValidateRequest() error {
	if p.Mode != 3 && p.Mode != 4 {
		return fmt.Errorf("validate NTP request mode %d: %v", p.Mode, ErrInvalidClientMode)
	}
	if p.Stratum > 16 {
		return fmt.Errorf("validate NTP request stratum %d: %v", p.Stratum, ErrInvalidStratum)
	}
	return nil
}
func NTPTime(v uint64) time.Time {
	sec := int64(v>>32) - 2208988800
	nano := int64((v & 0xffffffff) * 1e9 / 0x100000000)
	return time.Unix(sec, nano).UTC()
}
func EncodeTime(t time.Time) uint64 {
	sec := uint64(t.Unix() + 2208988800)
	frac := uint64((t.Nanosecond() << 32) / 1e9)
	return sec<<32 | frac
}
