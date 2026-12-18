package format

const (
	hijriEpochJDN      = 1948440 // 1 Muharram 1 AH (civil epoch)
	hijriCycleDays     = 10631   // 30-year cycle in the arithmetic calendar
	thaiBuddhistOffset = 543
)

// gregorianToJDN converts a proleptic Gregorian date to its integer Julian day
// number (Fliegel-Van Flandern formula).
func gregorianToJDN(y, m, d int) int {
	a := (14 - m) / 12
	yy := y + 4800 - a
	mm := m + 12*a - 3
	return d + (153*mm+2)/5 + 365*yy + yy/4 - yy/100 + yy/400 - 32045
}

func hijriLeap(year int) bool {
	return (11*(year%30)+14)%30 < 11
}

// gregorianToHijri converts a Gregorian calendar date to the arithmetic
// (civil/tabular) Islamic calendar used for Hijri formatting.
func gregorianToHijri(y, m, d int) (int, int, int) {
	days := gregorianToJDN(y, m, d) - hijriEpochJDN
	if days < 0 {
		return 0, 0, 0
	}
	cycles := days / hijriCycleDays
	rem := days % hijriCycleDays
	year := cycles*30 + 1
	for {
		yl := 354
		if hijriLeap(year) {
			yl = 355
		}
		if rem < yl {
			break
		}
		rem -= yl
		year++
	}
	month := 1
	for {
		ml := 29
		if month%2 == 1 {
			ml = 30
		}
		if month == 12 && hijriLeap(year) {
			ml = 30
		}
		if rem < ml {
			break
		}
		rem -= ml
		month++
	}
	return year, month, rem + 1
}
