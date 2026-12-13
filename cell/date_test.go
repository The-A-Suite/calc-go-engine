package cell

import "testing"

func TestDateToSerial(t *testing.T) {
	cases := []struct {
		y, m, d int
		want    int
		code    ErrorCode
	}{
		{1900, 1, 1, 1, ErrNone},
		{1900, 2, 28, 59, ErrNone},
		{1900, 3, 1, 61, ErrNone},
		{2024, 1, 1, 45292, ErrNone},
		{2024, 1, 0, 45291, ErrNone},  // day underflow
		{2024, 13, 1, 45658, ErrNone}, // month overflow -> 2025-01-01
		{1900, 1, 60, 0, ErrValue},    // would land on the phantom day
		{1900, 2, 29, 0, ErrValue},    // phantom 1900 leap day
		{1900, 1, 0, 0, ErrValue},     // before the epoch
		{9999, 12, 31, 2958465, ErrNone},
		{9999, 12, 32, 0, ErrNum},
		{9999, 13, 1, 0, ErrNum},
		{10000, 1, 1, 0, ErrNum},
		{-1, 1, 1, 0, ErrNum},
	}
	for _, c := range cases {
		got, code := DateToSerial(c.y, c.m, c.d)
		if got != c.want || code != c.code {
			t.Errorf("DateToSerial(%d,%d,%d) = (%d,%v), want (%d,%v)",
				c.y, c.m, c.d, got, code, c.want, c.code)
		}
	}
}

func TestDateTwoDigitYearWindow(t *testing.T) {
	// DATE adds 1900 to years in 0..1899 rather than using the 29/30 cutoff.
	y, m, d, code := SerialToDate(float64(mustSerial(t, 24, 1, 1)))
	if code != ErrNone || y != 1924 || m != 1 || d != 1 {
		t.Fatalf("DATE(24,1,1) = %d-%d-%d (%v), want 1924-01-01", y, m, d, code)
	}
}

func mustSerial(t *testing.T, y, m, d int) int {
	t.Helper()
	s, code := DateToSerial(y, m, d)
	if code != ErrNone {
		t.Fatalf("DateToSerial(%d,%d,%d) = %v", y, m, d, code)
	}
	return s
}

func TestSerialToDate(t *testing.T) {
	cases := []struct {
		serial  float64
		y, m, d int
		code    ErrorCode
	}{
		{0, 1900, 1, 0, ErrNone},
		{1, 1900, 1, 1, ErrNone},
		{59, 1900, 2, 28, ErrNone},
		{60, 1900, 2, 29, ErrNone},
		{61, 1900, 3, 1, ErrNone},
		{45292.75, 2024, 1, 1, ErrNone}, // time part ignored
		{2958465, 9999, 12, 31, ErrNone},
		{-1, 0, 0, 0, ErrNum},
		{2958466, 0, 0, 0, ErrNum},
	}
	for _, c := range cases {
		y, m, d, code := SerialToDate(c.serial)
		if y != c.y || m != c.m || d != c.d || code != c.code {
			t.Errorf("SerialToDate(%v) = (%d,%d,%d,%v), want (%d,%d,%d,%v)",
				c.serial, y, m, d, code, c.y, c.m, c.d, c.code)
		}
	}
}

func TestDateSerialRoundTrip(t *testing.T) {
	for serial := 1; serial <= 100; serial++ {
		if serial == 60 {
			continue // phantom day has no civil date
		}
		y, m, d, code := SerialToDate(float64(serial))
		if code != ErrNone {
			t.Fatalf("SerialToDate(%d) = %v", serial, code)
		}
		got, code := DateToSerial(y, m, d)
		if code != ErrNone || got != serial {
			t.Fatalf("round trip %d -> %d-%d-%d -> %d (%v)", serial, y, m, d, got, code)
		}
	}
	for serial := 2958400; serial <= 2958465; serial++ {
		y, m, d, _ := SerialToDate(float64(serial))
		if got, code := DateToSerial(y, m, d); code != ErrNone || got != serial {
			t.Fatalf("round trip %d -> %d-%d-%d -> %d (%v)", serial, y, m, d, got, code)
		}
	}
}
