package intern

import (
	"strings"
	"testing"
)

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

func TestInternerCeilingEpochAndSweep(t *testing.T) {
	in := New()
	in.SetMaxBytes(16)
	if got := in.MaxBytes(); got != 16 {
		t.Fatalf("MaxBytes = %d, want 16", got)
	}
	in.SetEpoch(1)
	a, ok := in.TryIntern("aaaa")
	if !ok || a == 0 {
		t.Fatalf("TryIntern(aaaa) = %d, %v", a, ok)
	}
	b, ok := in.TryIntern("bbbb")
	if !ok {
		t.Fatal("TryIntern(bbbb) failed")
	}
	if in.Bytes() != 8 {
		t.Fatalf("Bytes = %d, want 8", in.Bytes())
	}
	if in.LastSeen(a) != 1 {
		t.Fatalf("LastSeen(a) = %d, want 1", in.LastSeen(a))
	}
	if _, ok := in.TryIntern("cccccccccc"); ok {
		t.Fatal("over-ceiling allocation succeeded")
	}
	if again, ok := in.TryIntern("aaaa"); !ok || again != a {
		t.Fatalf("existing entry did not resolve over ceiling: %d, %v", again, ok)
	}
	c, ok := in.TryIntern("cccccccc")
	if !ok || in.Bytes() != 16 {
		t.Fatalf("TryIntern(cccccccc) = %d, %v, Bytes = %d", c, ok, in.Bytes())
	}
	if in.Len() != 4 {
		t.Fatalf("Len = %d, want 4", in.Len())
	}

	in.SetEpoch(2)
	freed := in.SweepEpoch(2, func(id uint32) bool { return id == a })
	if freed != 2 {
		t.Fatalf("SweepEpoch freed %d, want 2", freed)
	}
	if in.Get(b) != "" || in.Get(c) != "" {
		t.Fatal("swept IDs still resolve")
	}
	if in.Get(a) != "aaaa" {
		t.Fatalf("live ID lost: %q", in.Get(a))
	}
	if in.Bytes() != 4 || in.Len() != 2 {
		t.Fatalf("after sweep Bytes=%d Len=%d, want 4/2", in.Bytes(), in.Len())
	}
	if in.LastSeen(a) != 2 {
		t.Fatalf("LastSeen(a) = %d, want 2", in.LastSeen(a))
	}
	if id := in.Intern("dddd"); id == 0 {
		t.Fatal("allocation after sweep failed")
	}

	in.SetMaxBytes(0)
	if got := in.MaxBytes(); got != MaxInternedBytes {
		t.Fatalf("reset MaxBytes = %d, want %d", got, MaxInternedBytes)
	}

	limited := New()
	limited.SetMaxBytes(100)
	limited.TryIntern(strings.Repeat("x", 84))
	if limited.NeedsSweep() {
		t.Fatal("NeedsSweep true below 85%")
	}
	limited.TryIntern(strings.Repeat("y", 2))
	if !limited.NeedsSweep() {
		t.Fatal("NeedsSweep false at/above 85%")
	}
}
