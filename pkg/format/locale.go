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
	}
	InputFR = InputLocale{
		Decimal: ',', Thousands: ' ', ArgSep: ';', ArrayColSep: '\\', ArrayRowSep: ';',
		CurrencySymbol: "€", CaseLocale: "fr-FR", FuncAliases: aliasesFR(),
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

// Locale supplies localized names for date/time rendering. Zero-valued fields
// fall back to English.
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
