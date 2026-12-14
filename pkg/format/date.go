package format

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/The-A-Suite/calc-go-engine/internal/xdate"
)

// DateSystem selects the date epoch used to interpret a serial.
type DateSystem uint8

const (
	// Date1900 is Excel's default 1900-system epoch.
	Date1900 DateSystem = iota
	// Date1904 starts at serial 0 = 1904-01-01.
	Date1904
)

// Date renders a 1900-system serial with an Excel date/time format pattern.
// Supported tokens: yyyy/yy, m/mm/mmm/mmmm/mmmmm, d/dd/ddd/dddd, h/hh, m/mm
// (minutes when adjacent to an hour or second token), s/ss, fractional seconds
// (.0, .00, ...), AM/PM and A/P, and elapsed [h]/[m]/[s]. Quoted text, escapes
// and colors are handled like Number. Negative or out-of-range serials render
// as "#####", matching Excel's cell display.
func Date(serial float64, pattern string) (string, error) {
	return DateLocaleSystem(serial, pattern, English, Date1900)
}

// DateLocale is Date with localized month/weekday/AM-PM names.
func DateLocale(serial float64, pattern string, loc Locale) (string, error) {
	return DateLocaleSystem(serial, pattern, loc, Date1900)
}

// DateLocaleSystem is DateLocale with an explicit date epoch.
func DateLocaleSystem(serial float64, pattern string, loc Locale, sys DateSystem) (string, error) {
	if strings.EqualFold(pattern, "General") {
		return General(serial), nil
	}
	if math.IsNaN(serial) || math.IsInf(serial, 0) {
		return "#NUM!", nil
	}
	if serial < 0 {
		return "#####", nil
	}

	sections := splitSections(pattern)
	if len(sections) > 4 {
		return "", fmt.Errorf("format: %d sections (max 4)", len(sections))
	}
	sec, err := selectSection(sections, serial)
	if err != nil {
		return "", err
	}
	toks, err := tokenizeDatePattern(sec)
	if err != nil {
		return "", err
	}
	return renderDate(toks, serial, loc.withDefaults(), sys)
}

type dtKind uint8

const (
	dtLiteral dtKind = iota
	dtYear
	dtMonth
	dtDay
	dtWeekday
	dtHour
	dtMinute
	dtSecond
	dtFracSecond
	dtAMPM
	dtElapsedHour
	dtElapsedMinute
	dtElapsedSecond
)

type dtToken struct {
	kind  dtKind
	count int
	text  string
}

func tokenizeDatePattern(p string) ([]dtToken, error) {
	r := []rune(p)
	var toks []dtToken

	addLiteral := func(s string) {
		if s == "" {
			return
		}
		if n := len(toks); n > 0 && toks[n-1].kind == dtLiteral {
			toks[n-1].text += s
			return
		}
		toks = append(toks, dtToken{kind: dtLiteral, text: s})
	}

	for i := 0; i < len(r); {
		switch c := r[i]; {
		case c == '"':
			i++
			var b strings.Builder
			for i < len(r) && r[i] != '"' {
				b.WriteRune(r[i])
				i++
			}
			if i >= len(r) {
				return nil, fmt.Errorf("format: unterminated quoted literal")
			}
			i++
			addLiteral(b.String())
		case c == '\\':
			if i+1 >= len(r) {
				return nil, fmt.Errorf("format: dangling escape")
			}
			addLiteral(string(r[i+1]))
			i += 2
		case c == '_' || c == '*':
			if i+1 < len(r) {
				i++
			}
			addLiteral(" ")
			i++
		case c == '[':
			j := i + 1
			var b strings.Builder
			for j < len(r) && r[j] != ']' {
				b.WriteRune(r[j])
				j++
			}
			if j >= len(r) {
				return nil, fmt.Errorf("format: unterminated bracket token")
			}
			content := b.String()
			switch strings.ToLower(content) {
			case "h", "hh":
				toks = append(toks, dtToken{kind: dtElapsedHour, count: len(content)})
			case "m", "mm":
				toks = append(toks, dtToken{kind: dtElapsedMinute, count: len(content)})
			case "s", "ss":
				toks = append(toks, dtToken{kind: dtElapsedSecond, count: len(content)})
			case "$-f800": // system long date
				sub, err := tokenizeDatePattern("dddd, mmmm d, yyyy")
				if err != nil {
					return nil, err
				}
				toks = append(toks, sub...)
			case "$-f400": // system time
				sub, err := tokenizeDatePattern("h:mm:ss AM/PM")
				if err != nil {
					return nil, err
				}
				toks = append(toks, sub...)
			default:
				switch {
				case isColorToken(content):
					// no plain-text output
				case strings.HasPrefix(content, "$"):
					sym := content[1:]
					if k := strings.IndexByte(sym, '-'); k >= 0 {
						sym = sym[:k]
					}
					addLiteral(sym)
				default:
					if _, ok, _ := parseCondition(content); !ok {
						return nil, fmt.Errorf("format: unsupported bracket token %q", content)
					}
					// conditions were already consumed by section selection
				}
			}
			i = j + 1
		case c == '.' && i+1 < len(r) && r[i+1] == '0' && lastKind(toks) == dtSecond:
			j := i + 1
			for j < len(r) && r[j] == '0' {
				j++
			}
			addLiteral(".")
			toks = append(toks, dtToken{kind: dtFracSecond, count: j - i - 1})
			i = j
		case matchFold(r, i, "AM/PM"):
			toks = append(toks, dtToken{kind: dtAMPM, count: 5, text: string(r[i : i+5])})
			i += 5
		case matchFold(r, i, "A/P"):
			toks = append(toks, dtToken{kind: dtAMPM, count: 3, text: string(r[i : i+3])})
			i += 3
		case isDateLetter(c):
			start := i
			lower := unicode.ToLower(c)
			for i < len(r) && unicode.ToLower(r[i]) == lower {
				i++
			}
			n := i - start
			switch lower {
			case 'y':
				toks = append(toks, dtToken{kind: dtYear, count: n})
			case 'm':
				toks = append(toks, dtToken{kind: dtMonth, count: n})
			case 'd':
				if n >= 3 {
					toks = append(toks, dtToken{kind: dtWeekday, count: n})
				} else {
					toks = append(toks, dtToken{kind: dtDay, count: n})
				}
			case 'h':
				toks = append(toks, dtToken{kind: dtHour, count: n})
			case 's':
				toks = append(toks, dtToken{kind: dtSecond, count: n})
			}
		default:
			addLiteral(string(c))
			i++
		}
	}

	// Disambiguate m/mm: minutes when the nearest previous non-literal token is
	// an hour or the nearest next non-literal token is a second; otherwise
	// months. Separators such as ':' or '/' are ignored.
	for idx := range toks {
		if toks[idx].kind != dtMonth {
			continue
		}
		prevHour := prevNonLiteral(toks, idx) == dtHour
		nextSecond := nextNonLiteral(toks, idx) == dtSecond
		if prevHour || nextSecond {
			toks[idx].kind = dtMinute
		}
	}
	return toks, nil
}

func prevNonLiteral(toks []dtToken, idx int) dtKind {
	for i := idx - 1; i >= 0; i-- {
		switch toks[i].kind {
		case dtLiteral:
			continue
		case dtElapsedHour:
			return dtHour
		case dtElapsedSecond:
			return dtSecond
		default:
			return toks[i].kind
		}
	}
	return dtLiteral
}

func nextNonLiteral(toks []dtToken, idx int) dtKind {
	for i := idx + 1; i < len(toks); i++ {
		switch toks[i].kind {
		case dtLiteral:
			continue
		case dtElapsedHour:
			return dtHour
		case dtElapsedSecond:
			return dtSecond
		default:
			return toks[i].kind
		}
	}
	return dtLiteral
}

func lastKind(toks []dtToken) dtKind {
	if len(toks) == 0 {
		return dtLiteral
	}
	return toks[len(toks)-1].kind
}

func matchFold(r []rune, i int, lit string) bool {
	lr := []rune(lit)
	if i+len(lr) > len(r) {
		return false
	}
	for k, c := range lr {
		if unicode.ToLower(r[i+k]) != unicode.ToLower(c) {
			return false
		}
	}
	return true
}

func isDateLetter(c rune) bool {
	switch unicode.ToLower(c) {
	case 'y', 'm', 'd', 'h', 's':
		return true
	}
	return false
}

type dateParts struct {
	y, m, d   int
	weekday   int
	hour      int
	minute    int
	second    int
	fracTicks int64
	fracWidth int
	elapsedH  int64
	elapsedM  int64
	elapsedS  int64
}

func renderDate(toks []dtToken, serial float64, loc Locale, sys DateSystem) (string, error) {
	hasTime := false
	hasSecond, hasMinute, hasHour, hasAMPM := false, false, false, false
	fracWidth := 0
	for _, t := range toks {
		switch t.kind {
		case dtFracSecond:
			if t.count > fracWidth {
				fracWidth = t.count
			}
			hasTime, hasSecond = true, true
		case dtSecond, dtElapsedSecond:
			hasTime, hasSecond = true, true
		case dtMinute, dtElapsedMinute:
			hasTime, hasMinute = true, true
		case dtHour, dtElapsedHour:
			hasTime, hasHour = true, true
		case dtAMPM:
			hasTime, hasAMPM = true, true
		}
	}
	if fracWidth > 9 {
		return "", fmt.Errorf("format: more than 9 fractional-second digits")
	}

	var p dateParts
	var dayIdx int64
	if !hasTime {
		dayIdx = int64(math.Floor(serial))
	} else {
		rounded := serial
		switch {
		case fracWidth > 0:
			scale := math.Pow(10, float64(fracWidth))
			rounded = math.Round(serial*86400*scale) / (86400 * scale)
		case hasSecond:
			rounded = math.Round(serial*86400) / 86400
		case hasMinute:
			rounded = math.Round(serial*1440) / 1440
		case hasHour:
			rounded = math.Round(serial*24) / 24
		}

		dayIdx = int64(math.Floor(rounded))
		frac := rounded - float64(dayIdx)
		ticksPerSec := int64(1)
		if fracWidth > 0 {
			ticksPerSec = int64(math.Pow10(fracWidth))
		}
		ticksPerDay := 86400 * ticksPerSec
		ticks := int64(math.Round(frac * float64(ticksPerDay)))
		if ticks >= ticksPerDay {
			dayIdx++
			ticks -= ticksPerDay
		}
		secOfDay := ticks / ticksPerSec
		p.hour = int((secOfDay / 3600) % 24)
		p.minute = int((secOfDay / 60) % 60)
		p.second = int(secOfDay % 60)
		if fracWidth > 0 {
			p.fracTicks = ticks % ticksPerSec
			p.fracWidth = fracWidth
		}
		p.elapsedH = dayIdx*24 + secOfDay/3600
		p.elapsedM = dayIdx*1440 + secOfDay/60
		p.elapsedS = dayIdx*86400 + secOfDay
	}

	xsys := xdate.Sys1900
	if sys == Date1904 {
		xsys = xdate.Sys1904
	}
	y, m, d, ec := xdate.SerialToDateSys(xsys, float64(dayIdx))
	if ec != xdate.ErrNone {
		return "#####", nil
	}
	p.y, p.m, p.d = y, m, d
	p.weekday = weekdayIndexFor(sys, dayIdx)

	var b strings.Builder
	for _, t := range toks {
		switch t.kind {
		case dtLiteral:
			b.WriteString(t.text)
		case dtYear:
			if t.count <= 2 {
				b.WriteString(padInt(y%100, 2))
			} else {
				b.WriteString(padInt(y, 4))
			}
		case dtMonth:
			switch {
			case t.count == 1:
				b.WriteString(strconv.Itoa(m))
			case t.count == 2:
				b.WriteString(padInt(m, 2))
			case t.count == 3:
				b.WriteString(loc.MonthsAbbr[m-1])
			case t.count == 4:
				b.WriteString(loc.Months[m-1])
			default:
				b.WriteString(firstRune(loc.Months[m-1]))
			}
		case dtDay:
			switch {
			case t.count == 1:
				b.WriteString(strconv.Itoa(d))
			case t.count == 2:
				b.WriteString(padInt(d, 2))
			default:
				if t.count >= 4 {
					b.WriteString(loc.Weekdays[p.weekday])
				} else {
					b.WriteString(loc.WeekdaysAbbr[p.weekday])
				}
			}
		case dtWeekday:
			if t.count >= 4 {
				b.WriteString(loc.Weekdays[p.weekday])
			} else {
				b.WriteString(loc.WeekdaysAbbr[p.weekday])
			}
		case dtHour:
			h := p.hour
			if hasAMPM {
				h %= 12
				if h == 0 {
					h = 12
				}
			}
			if t.count >= 2 {
				b.WriteString(padInt(h, 2))
			} else {
				b.WriteString(strconv.Itoa(h))
			}
		case dtMinute:
			if t.count >= 2 {
				b.WriteString(padInt(p.minute, 2))
			} else {
				b.WriteString(strconv.Itoa(p.minute))
			}
		case dtSecond:
			if t.count >= 2 {
				b.WriteString(padInt(p.second, 2))
			} else {
				b.WriteString(strconv.Itoa(p.second))
			}
		case dtFracSecond:
			b.WriteString(fracString(p.fracTicks, p.fracWidth, t.count))
		case dtAMPM:
			am, pm := loc.AM, loc.PM
			if len([]rune(t.text)) == 3 { // A/P
				am, pm = firstRune(am), firstRune(pm)
			}
			label := am
			if p.hour >= 12 {
				label = pm
			}
			if t.text == strings.ToLower(t.text) {
				label = strings.ToLower(label)
			}
			b.WriteString(label)
		case dtElapsedHour:
			b.WriteString(padInt64(p.elapsedH, t.count))
		case dtElapsedMinute:
			b.WriteString(padInt64(p.elapsedM, t.count))
		case dtElapsedSecond:
			b.WriteString(padInt64(p.elapsedS, t.count))
		}
	}
	return b.String(), nil
}

// weekdayIndexFor maps a day number in sys to Excel's weekday, where serial 1
// (1900-01-01) is Sunday and the phantom day 60 is Wednesday. In the 1904
// system serial 0 (1904-01-01) is Friday, matching the 1462-day offset.
func weekdayIndexFor(sys DateSystem, day int64) int {
	if sys == Date1904 {
		day += xdate.Offset1904
	}
	wd := (day - 1) % 7
	if wd < 0 {
		wd += 7
	}
	return int(wd)
}

func fracString(ticks int64, width, want int) string {
	s := padInt64(ticks, width)
	if want <= len(s) {
		return s[:want]
	}
	return s + strings.Repeat("0", want-len(s))
}

func padInt(v, width int) string {
	s := strconv.Itoa(v)
	for len(s) < width {
		s = "0" + s
	}
	return s
}

func padInt64(v int64, width int) string {
	s := strconv.FormatInt(v, 10)
	for len(s) < width {
		s = "0" + s
	}
	return s
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}
