package cell

import "github.com/The-A-Suite/calc-go-engine/internal/xdate"

// Excel's default 1900 date system. Serial 1 is 1900-01-01; serial 60 is the
// phantom 1900-02-29 (Lotus compatibility), so every date on or after
// 1900-03-01 is shifted one day from the Gregorian calendar. Serial 0 is
// 1900-01-00, a value that can be read but not constructed. The 1904 system is
// not modeled yet (workbook-level date systems land with file fidelity, v5).
//
// The conversion itself lives in internal/xdate so pkg/format can share it.

// DateToSerial converts a DATE(y, m, d) triple to a 1900-system serial.
func DateToSerial(year, month, day int) (int, ErrorCode) {
	serial, ec := xdate.DateToSerial(year, month, day)
	return serial, mapDateError(ec)
}

// SerialToDate extracts the calendar date part of a 1900-system serial.
func SerialToDate(serial float64) (year, month, day int, code ErrorCode) {
	year, month, day, ec := xdate.SerialToDate(serial)
	return year, month, day, mapDateError(ec)
}

func mapDateError(ec xdate.ErrorCode) ErrorCode {
	switch ec {
	case xdate.ErrValue:
		return ErrValue
	case xdate.ErrNum:
		return ErrNum
	}
	return ErrNone
}
