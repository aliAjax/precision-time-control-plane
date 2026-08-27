package bmca

import "testing"

func TestSelectDeterministic(t *testing.T) {
	a, ok := Select([]Announce{{Identity: "b", Priority1: 100}, {Identity: "a", Priority1: 100}})
	if !ok || a.Identity != "a" {
		t.Fatal(a)
	}
}
