package format

import "testing"

func TestLocaleTablesAndDefaults(t *testing.T) {
	en := (InputLocale{}).WithDefaults()
	if en.Decimal != '.' || en.Thousands != ',' || en.ArgSep != ',' ||
		en.ArrayColSep != ',' || en.ArrayRowSep != ';' || en.CaseLocale != "en-US" {
		t.Fatalf("en defaults = %+v", en)
	}
	de := (InputLocale{Decimal: ','}).WithDefaults()
	if de.Thousands != '.' || de.ArgSep != ';' || de.ArrayColSep != '\\' ||
		de.ArrayRowSep != ';' {
		t.Fatalf("comma-decimal defaults = %+v", de)
	}
	if InputDE.FuncAliases["SUMME"] != "SUM" || InputDE.FuncAliases["WAHR"] != "TRUE" {
		t.Errorf("German aliases missing: %v", InputDE.FuncAliases)
	}
	if InputFR.FuncAliases["SOMME"] != "SUM" || InputFR.FuncAliases["VRAI"] != "TRUE" {
		t.Errorf("French aliases missing: %v", InputFR.FuncAliases)
	}

	if got, err := DateLocale(45292, "mmmm d yyyy", German); err != nil || got != "Januar 1 2024" {
		t.Errorf("German date = %q, %v", got, err)
	}
	if got, err := DateLocale(1, "dddd", German); err != nil || got != "Sonntag" {
		t.Errorf("German weekday = %q, %v", got, err)
	}
	if got, err := DateLocale(45292, "mmmm d yyyy", French); err != nil || got != "janvier 1 2024" {
		t.Errorf("French date = %q, %v", got, err)
	}
	if got, err := DateLocale(1, "dddd", French); err != nil || got != "dimanche" {
		t.Errorf("French weekday = %q, %v", got, err)
	}
}
