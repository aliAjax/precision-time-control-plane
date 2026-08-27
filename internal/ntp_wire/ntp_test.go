package ntp_wire

import (
	"testing"
	"time"
)

func TestNTPRoundTrip(t *testing.T) {
	p := Packet{Version: 4, Mode: 3, Stratum: 2, Transmit: EncodeTime(time.Now())}
	b, e := p.Encode()
	if e != nil {
		t.Fatal(e)
	}
	q, e := Decode(b)
	if e != nil || q.Version != 4 || q.Mode != 3 {
		t.Fatalf("%+v %v", q, e)
	}
}
func TestMeasurement(t *testing.T) {
	t1 := time.Unix(1, 0)
	m, e := Calculate(t1, t1.Add(time.Millisecond), t1.Add(2*time.Millisecond), t1.Add(3*time.Millisecond))
	if e != nil || m.Delay != 2*time.Millisecond {
		t.Fatalf("%+v %v", m, e)
	}
}
