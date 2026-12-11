// Package sqlbind translates APEX-style :NAME bind variables to Postgres
// positional parameters.
package sqlbind

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Translate replaces :NAME binds with $n. Repeated names reuse the same $n.
// Binds inside string literals, quoted identifiers, comments, dollar-quoted
// bodies, and ::casts are left alone. names are upper-case, in $n order.
func Translate(sql string) (out string, names []string, err error) {
	return translate(sql, nil)
}

// translate is Translate with binds named in text emitted as $n::text.
func translate(sql string, text map[string]bool) (out string, names []string, err error) {
	out, names, _, err = translateSpans(sql, text)
	return out, names, err
}

// bindSpan records where one :NAME bind of the source went in the output:
// byte ranges [srcStart,srcEnd) of the source and [outStart,outEnd) of the
// translated SQL.
type bindSpan struct{ srcStart, srcEnd, outStart, outEnd int }

// translateSpans is translate that also reports the bind replacement spans.
func translateSpans(sql string, text map[string]bool) (out string, names []string, spans []bindSpan, err error) {
	var b strings.Builder
	b.Grow(len(sql) + 8)
	index := map[string]int{}
	n := len(sql)

	for i := 0; i < n; {
		c := sql[i]
		switch {
		case c == '\'':
			// E'...' strings allow backslash escapes; the E was already copied.
			escapes := i > 0 && (sql[i-1] == 'E' || sql[i-1] == 'e') && (i < 2 || !isIdent(sql[i-2]))
			j, ok := skipQuoted(sql, i, '\'', escapes)
			if !ok {
				return "", nil, nil, errors.New("unterminated string literal")
			}
			b.WriteString(sql[i:j])
			i = j
		case c == '"':
			j, ok := skipQuoted(sql, i, '"', false)
			if !ok {
				return "", nil, nil, errors.New("unterminated quoted identifier")
			}
			b.WriteString(sql[i:j])
			i = j
		case c == '-' && i+1 < n && sql[i+1] == '-':
			j := strings.IndexByte(sql[i:], '\n')
			if j < 0 {
				j = n - i
			}
			b.WriteString(sql[i : i+j])
			i += j
		case c == '/' && i+1 < n && sql[i+1] == '*':
			j := strings.Index(sql[i+2:], "*/")
			if j < 0 {
				return "", nil, nil, errors.New("unterminated block comment")
			}
			end := i + 2 + j + 2
			b.WriteString(sql[i:end])
			i = end
		case c == '$':
			if tag, ok := dollarTag(sql, i); ok {
				j := strings.Index(sql[i+len(tag):], tag)
				if j < 0 {
					return "", nil, nil, errors.New("unterminated dollar-quoted string")
				}
				end := i + len(tag) + j + len(tag)
				b.WriteString(sql[i:end])
				i = end
			} else {
				b.WriteByte(c)
				i++
			}
		case c == ':' && i+1 < n && sql[i+1] == ':':
			b.WriteString("::")
			i += 2
		case c == ':' && i+1 < n && isIdentStart(sql[i+1]) && (i == 0 || !isIdent(sql[i-1])):
			j := i + 1
			for j < n && isBindChar(sql[j]) {
				j++
			}
			name := strings.ToUpper(sql[i+1 : j])
			pos, seen := index[name]
			if !seen {
				names = append(names, name)
				pos = len(names)
				index[name] = pos
			}
			outStart := b.Len()
			b.WriteString("$" + strconv.Itoa(pos))
			if text[name] {
				b.WriteString("::text")
			}
			spans = append(spans, bindSpan{i, j, outStart, b.Len()})
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), names, spans, nil
}

// Args resolves names to query arguments. Missing or empty values become
// nil (SQL NULL), matching APEX where an empty item is null.
func Args(names []string, resolve func(name string) (string, bool)) []any {
	args := make([]any, len(names))
	for i, name := range names {
		if v, ok := resolve(name); ok && v != "" {
			args[i] = v
		}
	}
	return args
}

// skipQuoted returns the index just past the closing quote starting at i.
// A doubled quote is an escaped quote; with backslash escapes, \x is skipped.
func skipQuoted(s string, i int, q byte, backslash bool) (int, bool) {
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '\\':
			if backslash {
				j++
			}
		case q:
			if j+1 < len(s) && s[j+1] == q {
				j++
				continue
			}
			return j + 1, true
		}
	}
	return 0, false
}

// dollarTag reports the $tag$ opening at i, if any.
func dollarTag(s string, i int) (string, bool) {
	if i > 0 && isIdent(s[i-1]) {
		return "", false // e.g. part of an identifier
	}
	j := i + 1
	for j < len(s) && s[j] != '$' {
		if !isIdent(s[j]) || (j == i+1 && s[j] >= '0' && s[j] <= '9') {
			return "", false // $1 positional parameter, or not a tag
		}
		j++
	}
	if j >= len(s) {
		return "", false
	}
	return s[i : j+1], true
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdent(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

func isBindChar(c byte) bool {
	return isIdent(c) || c == '$' || c == '#'
}

// Probed is the result of Probe: the translated SQL, its bind names, and the
// means to map positions in the translated SQL back to the source.
type Probed struct {
	SQL   string
	Names []string
	src   string
	spans []bindSpan
}

// SourcePos maps pos, a 1-based character position in p.SQL (as Postgres
// reports error positions), to the 1-based character (rune) position in the
// source SQL. A position inside a rewritten bind maps to the start of that
// bind's :NAME. pos <= 0 is returned unchanged.
func (p *Probed) SourcePos(pos int) int {
	if pos <= 0 {
		return pos
	}
	// 1-based character position -> byte offset in the translated SQL.
	off := 0
	for n := 1; n < pos && off < len(p.SQL); n++ {
		_, size := utf8.DecodeRuneInString(p.SQL[off:])
		off += size
	}
	delta := 0
	for _, sp := range p.spans {
		if off >= sp.outEnd {
			delta += (sp.srcEnd - sp.srcStart) - (sp.outEnd - sp.outStart)
			continue
		}
		if off >= sp.outStart {
			return utf8.RuneCountInString(p.src[:sp.srcStart]) + 1
		}
		break
	}
	return utf8.RuneCountInString(p.src[:min(off+delta, len(p.src))]) + 1
}
