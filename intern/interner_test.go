package intern

import "testing"

func TestInternStableAndReserved(t *testing.T) {
	in := New()
	if id := in.Intern(""); id != 0 {
		t.Fatalf("Intern(\"\") = %d, want 0", id)
	}
	a := in.Intern("hello")
	b := in.Intern("hello")
	if a != b {
		t.Fatalf("unstable IDs: %d vs %d", a, b)
	}
	if a == 0 {
		t.Fatal("non-empty string must have non-zero ID")
	}
	if got := in.Get(a); got != "hello" {
		t.Fatalf("Get = %q", got)
	}
	if got := in.Get(9999); got != "" {
		t.Fatalf("unknown ID should resolve to empty, got %q", got)
	}
}
