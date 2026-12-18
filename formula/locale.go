package formula

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/The-A-Suite/calc-go-engine/pkg/format"
)

// TranslateLocalized converts a localized formula string (for example de-DE
// with decimal commas, semicolon argument separators, and localized function
// aliases) into canonical en-US formula text. Strings, quoted sheet names,
// structured references, and the leading '=' are preserved.
func TranslateLocalized(src string, loc format.InputLocale) (string, error) {
	loc = loc.WithDefaults()
	aliases := normalizeAliases(loc.FuncAliases)
	errorAliases := normalizeAliases(loc.ErrorAliases)
	prefix := ""
	work := src
	if strings.HasPrefix(work, "=") {
		prefix = "="
		work = work[1:]
	}
	var b strings.Builder
	b.WriteString(prefix)
	var stack []byte
	for i := 0; i < len(work); {
		c := work[i]
		switch c {
		case '"':
			end, ok := scanStringLiteral(work, i)
			if !ok {
				return "", fmt.Errorf("formula: unterminated string at %d", i)
			}
			b.WriteString(work[i:end])
			i = end
		case '\'':
			end, ok := scanQuotedSheet(work, i)
			if !ok {
				return "", fmt.Errorf("formula: unterminated sheet name at %d", i)
			}
			b.WriteString(work[i:end])
			i = end
		case '[':
			end, ok := scanBracketSegment(work, i)
			if !ok {
				return "", fmt.Errorf("formula: unterminated bracket at %d", i)
			}
			b.WriteString(work[i:end])
			i = end
		case '#':
			end := i + 1
			for end < len(work) {
				r, size := utf8.DecodeRuneInString(work[end:])
				if !isErrorLiteralRune(r) {
					break
				}
				end += size
			}
			raw := work[i:end]
			if repl, ok := errorAliases[strings.ToUpper(raw)]; ok {
				b.WriteString(repl)
			} else {
				b.WriteString(raw)
			}
			i = end
		case '(', '{':
			stack = append(stack, c)
			b.WriteByte(c)
			i++
		case ')', '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			b.WriteByte(c)
			i++
		default:
			if startsLocalizedNumber(work, i, loc) {
				end, text, err := scanLocalizedNumber(work, i, loc)
				if err != nil {
					return "", err
				}
				b.WriteString(text)
				i = end
				continue
			}
			r, size := utf8.DecodeRuneInString(work[i:])
			if isLocaleIdentStart(r) {
				end := i + size
				for end < len(work) {
					rr, ss := utf8.DecodeRuneInString(work[end:])
					if !isLocaleIdentPart(rr) {
						break
					}
					end += ss
				}
				raw := work[i:end]
				next := end
				for next < len(work) && (work[next] == ' ' || work[next] == '\t') {
					next++
				}
				isSheet := next < len(work) && work[next] == '!'
				if !isSheet {
					if repl, ok := aliases[strings.ToUpper(raw)]; ok {
						isCall := next < len(work) && work[next] == '('
						isBool := repl == "TRUE" || repl == "FALSE"
						if isCall || isBool {
							b.WriteString(repl)
							i = end
							continue
						}
					}
				}
				b.WriteString(raw)
				i = end
				continue
			}
			inArray := len(stack) > 0 && stack[len(stack)-1] == '{'
			if inArray && r == loc.ArrayColSep {
				b.WriteByte(',')
				i += size
				continue
			}
			if inArray && r == loc.ArrayRowSep {
				b.WriteByte(';')
				i += size
				continue
			}
			if r == loc.ArgSep {
				b.WriteByte(',')
				i += size
				continue
			}
			b.WriteRune(r)
			i += size
		}
	}
	out := b.String()
	if len(out) > MaxFormulaChars+len(prefix) {
		return "", fmt.Errorf("formula: translated formula exceeds %d characters", MaxFormulaChars)
	}
	return out, nil
}

// ParseLocalized translates a localized formula and parses it into the
// canonical AST.
func ParseLocalized(src string, sheet uint16, sheets SheetResolver, loc format.InputLocale) (Node, error) {
	canonical, err := TranslateLocalized(src, loc)
	if err != nil {
		return nil, err
	}
	return ParseWithSheets(canonical, sheet, sheets)
}

// ToLocalized converts a canonical en-US formula into localized input syntax:
// decimal points become the locale decimal separator, argument and array
// separators are localized, and canonical function/boolean names are replaced
// by their localized aliases when available. References, strings, structured
// references, and the leading '=' are preserved.
func ToLocalized(src string, sheet uint16, sheets SheetResolver, loc format.InputLocale) (string, error) {
	loc = loc.WithDefaults()
	rev := reverseAliases(loc.FuncAliases)
	errRev := reverseAliases(loc.ErrorAliases)
	prefix := ""
	work := src
	if strings.HasPrefix(work, "=") {
		prefix = "="
		work = work[1:]
	}
	lex, err := NewLexerWithSheets(work, sheet, sheets)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(prefix)
	var stack []byte
	last := 0
	for {
		tok, err := lex.Next()
		if err != nil {
			return "", err
		}
		if tok.Kind == TokEOF {
			break
		}
		var end int
		var replacement string
		switch tok.Kind {
		case TokLParen:
			stack = append(stack, '(')
			continue
		case TokRParen:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		case TokLBrace:
			stack = append(stack, '{')
			continue
		case TokRBrace:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		case TokError:
			repl, ok := errRev[strings.ToUpper(tok.Text)]
			if !ok {
				continue
			}
			end = tok.Pos + len(tok.Text)
			replacement = repl
		case TokNumber:
			end = tok.Pos + len(tok.Text)
			replacement = tok.Text
			if loc.Decimal != '.' {
				replacement = strings.Replace(replacement, ".", string(loc.Decimal), 1)
			}
		case TokIdent, TokBool:
			j := tok.Pos
			for j < len(work) && isIdentPart(work[j]) {
				j++
			}
			end = j
			raw := work[tok.Pos:j]
			repl, ok := rev[strings.ToUpper(raw)]
			if !ok {
				continue
			}
			replacement = repl
		case TokComma:
			end = tok.Pos + 1
			sep := loc.ArgSep
			if len(stack) > 0 && stack[len(stack)-1] == '{' {
				sep = loc.ArrayColSep
			}
			replacement = string(sep)
		case TokSemi:
			end = tok.Pos + 1
			sep := loc.ArgSep
			if len(stack) > 0 && stack[len(stack)-1] == '{' {
				sep = loc.ArrayRowSep
			}
			replacement = string(sep)
		default:
			continue
		}
		if tok.Pos < last || end > len(work) {
			return "", fmt.Errorf("formula: invalid token position while localizing")
		}
		b.WriteString(work[last:tok.Pos])
		b.WriteString(replacement)
		last = end
	}
	b.WriteString(work[last:])
	out := b.String()
	if len(out) > MaxFormulaChars+len(prefix) {
		return "", fmt.Errorf("formula: localized formula exceeds %d characters", MaxFormulaChars)
	}
	return out, nil
}

func normalizeAliases(aliases map[string]string) map[string]string {
	if len(aliases) == 0 {
		return nil
	}
	out := make(map[string]string, len(aliases))
	for k, v := range aliases {
		out[strings.ToUpper(k)] = v
	}
	return out
}

func reverseAliases(aliases map[string]string) map[string]string {
	if len(aliases) == 0 {
		return nil
	}
	keys := make([]string, 0, len(aliases))
	for k := range aliases {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]string, len(aliases))
	for _, k := range keys {
		cu := strings.ToUpper(aliases[k])
		if _, exists := out[cu]; !exists {
			out[cu] = k
		}
	}
	return out
}

func scanStringLiteral(s string, i int) (int, bool) {
	j := i + 1
	for j < len(s) {
		if s[j] == '"' {
			if j+1 < len(s) && s[j+1] == '"' {
				j += 2
				continue
			}
			return j + 1, true
		}
		j++
	}
	return len(s), false
}

func scanQuotedSheet(s string, i int) (int, bool) {
	j := i + 1
	for j < len(s) {
		if s[j] == '\'' {
			if j+1 < len(s) && s[j+1] == '\'' {
				j += 2
				continue
			}
			return j + 1, true
		}
		j++
	}
	return len(s), false
}

func scanBracketSegment(s string, i int) (int, bool) {
	j := i + 1
	depth := 1
	for j < len(s) && depth > 0 {
		ch := s[j]
		if ch == '\'' && j+1 < len(s) {
			j += 2
			continue
		}
		switch ch {
		case '[':
			depth++
		case ']':
			depth--
		}
		j++
	}
	if depth != 0 {
		return len(s), false
	}
	return j, true
}

func isLocaleIdentStart(r rune) bool {
	return unicode.IsLetter(r) || r == '_' || r == '$'
}

func isLocaleIdentPart(r rune) bool {
	return isLocaleIdentStart(r) || unicode.IsDigit(r) || r == '.'
}

func isErrorLiteralRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) ||
		r == '/' || r == '!' || r == '?' || r == '_' || r == '.'
}

func startsLocalizedNumber(s string, i int, loc format.InputLocale) bool {
	r, size := utf8.DecodeRuneInString(s[i:])
	if r >= '0' && r <= '9' {
		return true
	}
	if r != loc.Decimal || i+size >= len(s) {
		return false
	}
	next, _ := utf8.DecodeRuneInString(s[i+size:])
	return next >= '0' && next <= '9'
}

func scanLocalizedNumber(s string, i int, loc format.InputLocale) (int, string, error) {
	var b strings.Builder
	hasDigit := false
	seenDecimal := false
	grouping := loc.Thousands != loc.ArgSep && loc.Thousands != loc.Decimal
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
			hasDigit = true
			i += size
		case r == loc.Decimal:
			if seenDecimal {
				return i, "", fmt.Errorf("formula: invalid number at %d", i)
			}
			seenDecimal = true
			b.WriteByte('.')
			i += size
		case grouping && r == loc.Thousands:
			next := i + size
			if next < len(s) {
				nr, _ := utf8.DecodeRuneInString(s[next:])
				if nr >= '0' && nr <= '9' {
					i = next
					continue
				}
			}
			if !hasDigit {
				return i, "", fmt.Errorf("formula: invalid number at %d", i)
			}
			return i, b.String(), nil
		case r == 'e' || r == 'E':
			j := i + size
			if j < len(s) && (s[j] == '+' || s[j] == '-') {
				j++
			}
			if j < len(s) && s[j] >= '0' && s[j] <= '9' {
				b.WriteRune('e')
				i += size
				if i < len(s) && (s[i] == '+' || s[i] == '-') {
					b.WriteByte(s[i])
					i++
				}
				for i < len(s) && s[i] >= '0' && s[i] <= '9' {
					b.WriteByte(s[i])
					i++
				}
				return i, b.String(), nil
			}
			if !hasDigit {
				return i, "", fmt.Errorf("formula: invalid number at %d", i)
			}
			return i, b.String(), nil
		default:
			if !hasDigit {
				return i, "", fmt.Errorf("formula: invalid number at %d", i)
			}
			return i, b.String(), nil
		}
	}
	if !hasDigit {
		return i, "", fmt.Errorf("formula: invalid number at %d", i)
	}
	return i, b.String(), nil
}

func localeUpper(s, caseLocale string) string {
	if !strings.HasPrefix(strings.ToLower(caseLocale), "tr") {
		return strings.ToUpper(s)
	}
	var b strings.Builder
	for _, r := range s {
		switch r {
		case 'i':
			b.WriteRune('İ')
		case 'ı':
			b.WriteRune('I')
		default:
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

func localeLower(s, caseLocale string) string {
	if !strings.HasPrefix(strings.ToLower(caseLocale), "tr") {
		return strings.ToLower(s)
	}
	var b strings.Builder
	for _, r := range s {
		switch r {
		case 'I':
			b.WriteRune('ı')
		case 'İ':
			b.WriteRune('i')
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}
