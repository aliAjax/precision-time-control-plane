package ptp_wire

import "testing"

func TestRoundTripHeader(t *testing.T) {
	h := Header{Type: Sync, Version: 2, Domain: 4, Sequence: 12}
	b, e := h.Encode(SyncBody{Origin: Timestamp{Seconds: 3, Nanoseconds: 4}}.Encode())
	if e != nil {
		t.Fatal(e)
	}
	got, p, e := Decode(b)
	if e != nil || got.Sequence != 12 || len(p) != 10 {
		t.Fatalf("roundtrip: %#v %v", got, e)
	}
}
func TestRejectTLVOverrun(t *testing.T) {
	if _, e := ParseTLVs([]byte{0, 1, 0, 9, 1}); e == nil {
		t.Fatal("expected error")
	}
}
func TestSequenceWrap(t *testing.T) {
	var s SequenceTracker
	s.Observe(65535)
	if s.Observe(0) != "new" || s.Wraps() != 1 {
		t.Fatal(s)
	}
}
