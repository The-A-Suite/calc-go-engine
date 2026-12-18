package format

// InputLocale controls localized formula/numeric-text parsing and input
// formatting. Internal formula representation and .xlsx files stay canonical
// en-US; this table is the translation seam.
type InputLocale struct {
	Decimal        rune
	Thousands      rune
	ArgSep         rune
	ArrayColSep    rune
	ArrayRowSep    rune
	CurrencySymbol string
	CaseLocale     string
	// FuncAliases maps localized (case-insensitive) function/boolean names to
	// canonical English names, for example "SOMME" -> "SUM".
	FuncAliases map[string]string
	// ErrorAliases maps localized (case-insensitive) error literals to their
	// canonical en-US form, for example "#WERT!" -> "#VALUE!".
	ErrorAliases map[string]string
}

func errorAliasesDE() map[string]string {
	return map[string]string{
		"#WERT!":     "#VALUE!",
		"#BEZUG!":    "#REF!",
		"#ZAHL!":     "#NUM!",
		"#NV":        "#N/A",
		"#ÜBERLAUF!": "#SPILL!",
	}
}

func errorAliasesFR() map[string]string {
	return map[string]string{
		"#VALEUR!": "#VALUE!",
		"#NOM?":    "#NAME?",
		"#NOMBRE!": "#NUM!",
	}
}

func aliasesDE() map[string]string {
	return map[string]string{
		"SUMME": "SUM", "MITTELWERT": "AVERAGE", "ANZAHL": "COUNT",
		"ANZAHL2": "COUNTA", "ANZAHLLEEREZELLEN": "COUNTBLANK",
		"SUMMEWENN": "SUMIF", "SUMMEWENNS": "SUMIFS", "ZÄHLENWENN": "COUNTIF",
		"ZÄHLENWENNS": "COUNTIFS", "WENN": "IF", "WENNS": "IFS",
		"WENNFEHLER": "IFERROR", "WENNNV": "IFNA", "UND": "AND", "ODER": "OR",
		"XODER": "XOR", "NICHT": "NOT", "WAHR": "TRUE", "FALSCH": "FALSE",
		"ISTLEER": "ISBLANK", "ISTZAHL": "ISNUMBER", "ISTTEXT": "ISTEXT",
		"ISTLOG": "ISLOGICAL", "ISTFEHLER": "ISERROR", "ISTNV": "ISNA",
		"ISTGERADE": "ISEVEN", "ISTUNGERADE": "ISODD", "SUMMENPRODUKT": "SUMPRODUCT",
		"RUNDEN": "ROUND", "AUFRUNDEN": "ROUNDUP", "ABRUNDEN": "ROUNDDOWN",
		"GANZZAHL": "INT", "KÜRZEN": "TRUNC", "REST": "MOD", "POTENZ": "POWER",
		"WURZEL": "SQRT", "VORZEICHEN": "SIGN", "PRODUKT": "PRODUCT",
		"TEILERGEBNIS": "SUBTOTAL", "SVERWEIS": "VLOOKUP", "WVERWEIS": "HLOOKUP",
		"XVERWEIS": "XLOOKUP", "VERGLEICH": "MATCH", "WAHL": "CHOOSE",
		"ZEILE": "ROW", "SPALTE": "COLUMN", "ZEILEN": "ROWS", "SPALTEN": "COLUMNS",
		"VERSCHIEBUNG": "OFFSET", "INDIREKT": "INDIRECT", "ADRESSE": "ADDRESS",
		"LÄNGE": "LEN", "LINKS": "LEFT", "RECHTS": "RIGHT", "TEIL": "MID",
		"FINDEN": "FIND", "SUCHEN": "SEARCH", "WECHSELN": "SUBSTITUTE",
		"ERSETZEN": "REPLACE", "GLÄTTEN": "TRIM", "SÄUBERN": "CLEAN",
		"GROSS": "UPPER", "KLEIN": "LOWER", "GROSS2": "PROPER",
		"VERKETTEN": "CONCATENATE", "TEXTKETTE": "CONCAT", "TEXTVERKETTEN": "TEXTJOIN",
		"WIEDERHOLEN": "REPT", "IDENTISCH": "EXACT", "ZEICHEN": "CHAR",
		"CODE": "CODE", "WERT": "VALUE", "ZAHLENWERT": "NUMBERVALUE",
		"DATUM": "DATE", "ZEIT": "TIME", "JAHR": "YEAR", "MONAT": "MONTH",
		"TAG": "DAY", "STUNDE": "HOUR", "MINUTE": "MINUTE", "SEKUNDE": "SECOND",
		"HEUTE": "TODAY", "JETZT": "NOW", "TAGE": "DAYS", "WOCHENTAG": "WEEKDAY",
		"ARBEITSTAG": "WORKDAY", "NETTOARBEITSTAGE": "NETWORKDAYS",
		"EDATUM": "EDATE", "MONATSENDE": "EOMONTH", "DATUMDIFF": "DATEDIF",
		"RMZ": "PMT", "ZW": "FV", "BW": "PV", "ZZR": "NPER", "ZINS": "RATE",
		"NBW": "NPV", "IKV": "IRR", "AW": "SLN", "DIA": "SYD",
		"MEDIAN": "MEDIAN", "ZUFALLSZAHL": "RAND", "ZUFALLSBEREICH": "RANDBETWEEN",
		"MITTELWERTWENN": "AVERAGEIF", "MITTELWERTWENNS": "AVERAGEIFS",
		"MINWENNS": "MINIFS", "MAXWENNS": "MAXIFS", "KGRÖSSTE": "LARGE",
		"KKLEINSTE": "SMALL", "RANG.GLEICH": "RANK.EQ", "RANG.MITTELW": "RANK.AVG",
		"MODUS.EINF": "MODE.SNGL", "MODUS.VIELF": "MODE.MULT",
		"OBERGRENZE": "CEILING", "OBERGRENZE.MATH": "CEILING.MATH",
		"UNTERGRENZE": "FLOOR", "UNTERGRENZE.MATH": "FLOOR.MATH",
		"VRUNDEN": "MROUND", "GGT": "GCD", "KGV": "LCM", "FAKULTÄT": "FACT",
		"XVERGLEICH": "XMATCH", "TAG360": "DAYS360", "KALENDERWOCHE": "WEEKNUM",
		"ISOKALENDERWOCHE": "ISOWEEKNUM", "DATUMWERT": "DATEVALUE",
		"ZEITWERT": "TIMEVALUE", "BRTEILJAHRE": "YEARFRAC",
		"NETTOARBEITSTAGE.INTL": "NETWORKDAYS.INTL",
		"ARBEITSTAG.INTL":       "WORKDAY.INTL",
		"ISTKTEXT":              "ISNONTEXT", "TYP": "TYPE", "FEHLER.TYP": "ERROR.TYPE",
		"NV": "NA", "UNIZEICHEN": "UNICHAR",
		"EFFEKTIV": "EFFECT", "SEQUENZ": "SEQUENCE", "ZUFALLSMATRIX": "RANDARRAY",
		"SORTIEREN": "SORT", "SORTIERENNACH": "SORTBY", "EINDEUTIG": "UNIQUE",
		"HSTAPELN": "HSTACK", "VSTAPELN": "VSTACK", "ÜBERNEHMEN": "TAKE",
		"WEGLASSEN": "DROP", "ERWEITERN": "EXPAND",
		"SPALTENWAHL": "CHOOSECOLS", "ZEILENWAHL": "CHOOSEROWS",
		"TEXTTEILEN": "TEXTSPLIT", "TEXTVOR": "TEXTBEFORE", "TEXTNACH": "TEXTAFTER",
		"NACHZEILE": "BYROW", "NACHSPALTE": "BYCOL", "REDUZIEREN": "REDUCE",
	}
}

func aliasesFR() map[string]string {
	return map[string]string{
		"SOMME": "SUM", "MOYENNE": "AVERAGE", "NB": "COUNT", "NBVAL": "COUNTA",
		"NB.VIDE": "COUNTBLANK", "SOMME.SI": "SUMIF", "SOMME.SI.ENS": "SUMIFS",
		"NB.SI": "COUNTIF", "NB.SI.ENS": "COUNTIFS", "SI": "IF", "SI.CONDITIONS": "IFS",
		"SIERREUR": "IFERROR", "SI.NON.DISP": "IFNA", "ET": "AND", "OU": "OR",
		"OUX": "XOR", "NON": "NOT", "VRAI": "TRUE", "FAUX": "FALSE",
		"ESTVIDE": "ISBLANK", "ESTNUM": "ISNUMBER", "ESTTEXTE": "ISTEXT",
		"ESTLOGIQUE": "ISLOGICAL", "ESTERREUR": "ISERROR", "ESTNA": "ISNA",
		"EST.PAIR": "ISEVEN", "EST.IMPAIR": "ISODD", "SOMMEPROD": "SUMPRODUCT",
		"ARRONDI": "ROUND", "ARRONDI.SUP": "ROUNDUP", "ARRONDI.INF": "ROUNDDOWN",
		"ENT": "INT", "TRONQUE": "TRUNC", "MOD": "MOD", "PUISSANCE": "POWER",
		"RACINE": "SQRT", "SIGNE": "SIGN", "PRODUIT": "PRODUCT",
		"SOUS.TOTAL": "SUBTOTAL", "RECHERCHEV": "VLOOKUP", "RECHERCHEH": "HLOOKUP",
		"RECHERCHEX": "XLOOKUP", "EQUIV": "MATCH", "CHOISIR": "CHOOSE",
		"LIGNE": "ROW", "COLONNE": "COLUMN", "LIGNES": "ROWS", "COLONNES": "COLUMNS",
		"DECALER": "OFFSET", "INDIRECT": "INDIRECT", "ADRESSE": "ADDRESS",
		"NBCAR": "LEN", "GAUCHE": "LEFT", "DROITE": "RIGHT", "STXT": "MID",
		"TROUVE": "FIND", "CHERCHE": "SEARCH", "SUBSTITUE": "SUBSTITUTE",
		"REMPLACER": "REPLACE", "SUPPRESPACE": "TRIM", "EPURAGE": "CLEAN",
		"MAJUSCULE": "UPPER", "MINUSCULE": "LOWER", "NOMPROPRE": "PROPER",
		"CONCATENER": "CONCATENATE", "ASSEMB": "CONCAT", "JOINDRE.TEXTE": "TEXTJOIN",
		"REPT": "REPT", "EXACT": "EXACT", "CAR": "CHAR", "CODE": "CODE",
		"CNUM": "VALUE", "NUMERO.SITUATION": "NUMBERVALUE",
		"DATE": "DATE", "TEMPS": "TIME", "ANNEE": "YEAR", "MOIS": "MONTH",
		"JOUR": "DAY", "HEURE": "HOUR", "MINUTE": "MINUTE", "SECONDE": "SECOND",
		"AUJOURDHUI": "TODAY", "MAINTENANT": "NOW", "JOURS": "DAYS",
		"JOURSEM": "WEEKDAY", "SERIE.JOUR.OUVRE": "WORKDAY",
		"NB.JOURS.OUVRES": "NETWORKDAYS", "MOIS.DECALER": "EDATE",
		"FIN.MOIS": "EOMONTH", "DATEDIF": "DATEDIF", "VPM": "PMT", "VC": "FV",
		"VA": "PV", "NPM": "NPER", "TAUX": "RATE", "VAN": "NPV", "TRI": "IRR",
		"AMORLIN": "SLN", "SYD": "SYD", "ALEA": "RAND", "ALEA.ENTRE.BORNES": "RANDBETWEEN",
		"MOYENNE.SI": "AVERAGEIF", "MOYENNE.SI.ENS": "AVERAGEIFS",
		"MIN.SI.ENS": "MINIFS", "MAX.SI.ENS": "MAXIFS",
		"GRANDE.VALEUR": "LARGE", "PETITE.VALEUR": "SMALL",
		"RANG.EQ": "RANK.EQ", "RANG.MOYENNE": "RANK.AVG",
		"MODE.SIMPLE": "MODE.SNGL", "MODE.MULTIPLE": "MODE.MULT",
		"PLAFOND": "CEILING", "PLANCHER": "FLOOR", "PLAFOND.MATH": "CEILING.MATH",
		"PLANCHER.MATH": "FLOOR.MATH", "ARRONDI.AU.MULTIPLE": "MROUND",
		"PGCD": "GCD", "PPCM": "LCM", "JOURS360": "DAYS360",
		"NO.SEMAINE": "WEEKNUM", "NO.SEMAINE.ISO": "ISOWEEKNUM",
		"FRACTION.ANNEE": "YEARFRAC", "NB.JOURS.OUVRES.INTL": "NETWORKDAYS.INTL",
		"SERIE.JOUR.OUVRE.INTL": "WORKDAY.INTL",
		"ESTNONTEXTE":           "ISNONTEXT", "ERREUR.TYPE": "ERROR.TYPE", "UNICAR": "UNICHAR",
		"FEUILLE": "SHEET", "FEUILLES": "SHEETS", "FORMULETEXTE": "FORMULATEXT",
		"ESTFORMULE": "ISFORMULA", "CELLULE": "CELL", "ZONES": "AREAS",
		"FILTRE": "FILTER", "TRIER": "SORT", "TRIERPAR": "SORTBY",
		"ALEA.MATRICE": "RANDARRAY", "ASSEMB.H": "HSTACK", "ASSEMB.V": "VSTACK",
		"FRACTIONNER.TEXTE": "TEXTSPLIT", "TEXTE.AVANT": "TEXTBEFORE",
		"TEXTE.APRES": "TEXTAFTER", "REDUIRE": "REDUCE",
		"PARLIGNE": "BYROW", "PARCOLONNE": "BYCOL",
	}
}

// Sample input locales. Zero-valued fields are filled by WithDefaults.
var (
	InputEN = InputLocale{
		Decimal: '.', Thousands: ',', ArgSep: ',', ArrayColSep: ',', ArrayRowSep: ';',
		CurrencySymbol: "$", CaseLocale: "en-US",
	}
	InputDE = InputLocale{
		Decimal: ',', Thousands: '.', ArgSep: ';', ArrayColSep: '\\', ArrayRowSep: ';',
		CurrencySymbol: "€", CaseLocale: "de-DE", FuncAliases: aliasesDE(),
		ErrorAliases: errorAliasesDE(),
	}
	InputFR = InputLocale{
		Decimal: ',', Thousands: ' ', ArgSep: ';', ArrayColSep: '\\', ArrayRowSep: ';',
		CurrencySymbol: "€", CaseLocale: "fr-FR", FuncAliases: aliasesFR(),
		ErrorAliases: errorAliasesFR(),
	}
)

// WithDefaults fills zero-valued separators/locale fields with canonical
// en-US values, selecting localized argument/array separators when the
// decimal separator is a comma.
func (l InputLocale) WithDefaults() InputLocale {
	if l.Decimal == 0 {
		l.Decimal = '.'
	}
	if l.Thousands == 0 {
		if l.Decimal == ',' {
			l.Thousands = '.'
		} else {
			l.Thousands = ','
		}
	}
	if l.ArgSep == 0 {
		if l.Decimal == ',' {
			l.ArgSep = ';'
		} else {
			l.ArgSep = ','
		}
	}
	if l.ArrayColSep == 0 {
		if l.ArgSep == ';' {
			l.ArrayColSep = '\\'
		} else {
			l.ArrayColSep = ','
		}
	}
	if l.ArrayRowSep == 0 {
		l.ArrayRowSep = ';'
	}
	if l.CaseLocale == "" {
		l.CaseLocale = "en-US"
	}
	return l
}

// Calendar selects the calendar system used to render date/time serials.
type Calendar uint8

const (
	// CalendarGregorian is the default Gregorian calendar.
	CalendarGregorian Calendar = iota
	// CalendarHijri renders dates in the arithmetic Islamic (Hijri) calendar.
	CalendarHijri
	// CalendarThai renders Gregorian dates with the Buddhist year (+543) and
	// Thai month/weekday names.
	CalendarThai
	// CalendarJapanese renders Gregorian dates with Japanese era tokens.
	CalendarJapanese
)

// Locale supplies localized names for date/time rendering. Zero-valued fields
// fall back to English.
type Locale struct {
	Months       [12]string
	MonthsAbbr   [12]string
	Weekdays     [7]string
	WeekdaysAbbr [7]string
	AM           string
	PM           string
	// CJK enables the CJK `aaa`/`aaaa` weekday tokens for this locale.
	CJK bool
	// Calendar selects a non-Gregorian calendar; zero is Gregorian.
	Calendar Calendar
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

// German locale names.
var German = Locale{
	Months:       [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"},
	MonthsAbbr:   [...]string{"Jan", "Feb", "Mär", "Apr", "Mai", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dez"},
	Weekdays:     [...]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"},
	WeekdaysAbbr: [...]string{"So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"},
	AM:           "AM",
	PM:           "PM",
}

// French locale names.
var French = Locale{
	Months:       [...]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"},
	MonthsAbbr:   [...]string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."},
	Weekdays:     [...]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"},
	WeekdaysAbbr: [...]string{"dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."},
	AM:           "AM",
	PM:           "PM",
}

// Japanese locale names including CJK weekday tokens.
var Japanese = Locale{
	Months:       [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	MonthsAbbr:   [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	Weekdays:     [...]string{"日曜日", "月曜日", "火曜日", "水曜日", "木曜日", "金曜日", "土曜日"},
	WeekdaysAbbr: [...]string{"日", "月", "火", "水", "木", "金", "土"},
	AM:           "午前",
	PM:           "午後",
	CJK:          true,
}

// Chinese is the Simplified Chinese locale.
var Chinese = Locale{
	Months:       [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	MonthsAbbr:   [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	Weekdays:     [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"},
	WeekdaysAbbr: [...]string{"日", "一", "二", "三", "四", "五", "六"},
	AM:           "上午",
	PM:           "下午",
	CJK:          true,
}

// ChineseTraditional is the Traditional Chinese locale.
var ChineseTraditional = Locale{
	Months:       [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	MonthsAbbr:   [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
	Weekdays:     [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"},
	WeekdaysAbbr: [...]string{"日", "一", "二", "三", "四", "五", "六"},
	AM:           "上午",
	PM:           "下午",
	CJK:          true,
}

// Korean is the Korean locale.
var Korean = Locale{
	Months:       [...]string{"1월", "2월", "3월", "4월", "5월", "6월", "7월", "8월", "9월", "10월", "11월", "12월"},
	MonthsAbbr:   [...]string{"1월", "2월", "3월", "4월", "5월", "6월", "7월", "8월", "9월", "10월", "11월", "12월"},
	Weekdays:     [...]string{"일요일", "월요일", "화요일", "수요일", "목요일", "금요일", "토요일"},
	WeekdaysAbbr: [...]string{"일", "월", "화", "수", "목", "금", "토"},
	AM:           "오전",
	PM:           "오후",
	CJK:          true,
}

// Thai is the Thai locale using the Buddhist calendar year (+543).
var Thai = Locale{
	Months:       [...]string{"มกราคม", "กุมภาพันธ์", "มีนาคม", "เมษายน", "พฤษภาคม", "มิถุนายน", "กรกฎาคม", "สิงหาคม", "กันยายน", "ตุลาคม", "พฤศจิกายน", "ธันวาคม"},
	MonthsAbbr:   [...]string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."},
	Weekdays:     [...]string{"อาทิตย์", "จันทร์", "อังคาร", "พุธ", "พฤหัสบดี", "ศุกร์", "เสาร์"},
	WeekdaysAbbr: [...]string{"อา.", "จ.", "อ.", "พ.", "พฤ.", "ศ.", "ส."},
	AM:           "AM",
	PM:           "PM",
	Calendar:     CalendarThai,
}

// Hijri is the transliterated Islamic (Hijri) calendar locale.
var Hijri = Locale{
	Months:       [...]string{"Muharram", "Safar", "Rabi al-awwal", "Rabi al-thani", "Jumada al-awwal", "Jumada al-thani", "Rajab", "Sha'ban", "Ramadan", "Shawwal", "Dhu al-Qi'dah", "Dhu al-Hijjah"},
	MonthsAbbr:   [...]string{"Muh", "Saf", "Rab I", "Rab II", "Jum I", "Jum II", "Raj", "Sha", "Ram", "Shaw", "Qid", "Hij"},
	Weekdays:     English.Weekdays,
	WeekdaysAbbr: English.WeekdaysAbbr,
	AM:           "AM",
	PM:           "PM",
	Calendar:     CalendarHijri,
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
