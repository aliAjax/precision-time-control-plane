package servo

import (
	"math"
	"testing"
)

func TestRejectNaN(t *testing.T) {
	c := New()
	if _, l := c.Update(Sample{OffsetNS: math.NaN()}); l != "FAILED" {
		t.Fatal(l)
	}
}
