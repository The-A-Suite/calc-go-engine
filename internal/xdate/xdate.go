// Package xdate implements Excel's 1900 date-system serial conversions. It is
// shared by cell (coercion) and pkg/format (rendering) so both agree on the
// phantom 1900 leap day and year handling. The 1904 system is not modeled yet.
package xdate

import "math"

// ErrorCode is a format-independent subset of Excel's errors.
type ErrorCode uint8

const (
	ErrNone ErrorCode = iota
	ErrValue
	ErrNum
)

// MaxSerial is 9999-12-31 in the 1900 system.
const MaxSerial = 2958465

var (
	// serialBaseEarly anchors serials 0..59 (1900-01-00 .. 1900-02-28).
	serialBaseEarly = daysFromCivil(1899, 12, 31)
	// serialBaseLate anchors serials 61+ after the phantom leap day.
	serialBaseLate = daysFromCivil(1899, 12, 30)
)

// DateToSerial converts a DATE(y, m, d) triple to a 1900-system serial.
// Arguments may overflow (month 13 or day 32 roll forward) and years 0..1899
// are interpreted as 1900..3799, matching Excel. Results before 1900-01-01 or
// on the phantom 1900-02-29 yield ErrValue; results after 9999-12-31 yield
// ErrNum.
func DateToSerial(year, month, day int) (int, ErrorCode) {
	if year < 0 || year > 9999 {
		return 0, ErrNum
	}
	if year < 1900 {
		year += 1900
	}
	y := year + floorDiv(month-1, 12)
	m := floorMod(month-1, 12) + 1
	if y < 1900 {
		return 0, ErrValue
	}

	var first int
	if y == 1900 && m <= 2 {
		first = daysFromCivil(y, m, 1) - serialBaseEarly
	} else {
		first = daysFromCivil(y, m, 1) - serialBaseLate
	}

	serial := first + day - 1
	if serial < 1 || serial == 60 {
		return 0, ErrValue
	}
	if serial > MaxSerial {
		return 0, ErrNum
	}
	return serial, ErrNone
}

// SerialToDate extracts the calendar date part of a 1900-system serial.
// Serial 60 maps to the phantom 1900-02-29 and serial 0 to 1900-01-00.
// Negative or out-of-range serials yield ErrNum.
func SerialToDate(serial float64) (year, month, day int, code ErrorCode) {
	if math.IsNaN(serial) || math.IsInf(serial, 0) {
		return 0, 0, 0, ErrNum
	}
	n := math.Floor(serial)
	if n < 0 || n > MaxSerial {
		return 0, 0, 0, ErrNum
	}
	switch i := int(n); {
	case i == 0:
		return 1900, 1, 0, ErrNone
	case i == 60:
		return 1900, 2, 29, ErrNone
	case i <= 59:
		year, month, day = civilFromDays(serialBaseEarly + i)
	default:
		year, month, day = civilFromDays(serialBaseLate + i)
	}
	return year, month, day, ErrNone
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func floorMod(a, b int) int { return a - floorDiv(a, b)*b }

// daysFromCivil returns days since 1970-01-01 for a proleptic Gregorian date
// (Howard Hinnant's algorithm; no time.Duration overflow).
func daysFromCivil(y, m, d int) int {
	if m <= 2 {
		y--
	}
	era := floorDiv(y, 400)
	yoe := y - era*400
	mp := m
	if m > 2 {
		mp -= 3
	} else {
		mp += 9
	}
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// civilFromDays is the inverse of daysFromCivil.
func civilFromDays(z int) (y, m, d int) {
	z += 719468
	era := floorDiv(z, 146097)
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y = yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d = doy - (153*mp+2)/5 + 1
	if mp < 10 {
		m = mp + 3
	} else {
		m = mp - 9
	}
	if m <= 2 {
		y++
	}
	return y, m, d
}
