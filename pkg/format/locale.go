package format

// InputLocale controls the separators used when parsing numeric text (VALUE).
type InputLocale struct {
	Decimal   rune
	Thousands rune
}

// Sample input locales. Full locale tables land with the v2 locale work.
var (
	InputEN = InputLocale{Decimal: '.', Thousands: ','}
	InputDE = InputLocale{Decimal: ',', Thousands: '.'}
	InputFR = InputLocale{Decimal: ',', Thousands: ' '}
)

// Locale supplies localized names for date/time rendering. It is the v2 seam
// for full locale tables; zero-valued fields fall back to English.
type Locale struct {
	Months       [12]string
	MonthsAbbr   [12]string
	Weekdays     [7]string
	WeekdaysAbbr [7]string
	AM           string
	PM           string
}

// English is the default locale.
var English = Locale{
	Months:       [...]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	MonthsAbbr:   [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	Weekdays:     [...]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
	WeekdaysAbbr: [...]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
	AM:           "AM",
	PM:           "PM",
}

func (l Locale) withDefaults() Locale {
	for i := range l.Months {
		if l.Months[i] == "" {
			l.Months[i] = English.Months[i]
		}
		if l.MonthsAbbr[i] == "" {
			l.MonthsAbbr[i] = English.MonthsAbbr[i]
		}
	}
	for i := range l.Weekdays {
		if l.Weekdays[i] == "" {
			l.Weekdays[i] = English.Weekdays[i]
		}
		if l.WeekdaysAbbr[i] == "" {
			l.WeekdaysAbbr[i] = English.WeekdaysAbbr[i]
		}
	}
	if l.AM == "" {
		l.AM = English.AM
	}
	if l.PM == "" {
		l.PM = English.PM
	}
	return l
}
