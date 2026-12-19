package bundlescan

import "slices"

// tokKind is a token's kind.
type tokKind int

const (
	tIdent tokKind = iota
	tPunct
	tString
	tTemplate
	tNumber
	tRegex
)

// token is one token of a script: its kind, its text and its offset.
// Comments and white space are dropped; a template literal's text between
// its expressions is one tTemplate token each, its expressions tokens of
// their own.
type token struct {
	kind tokKind
	text string
	off  int
}

// regexAfter are the keywords after which a slash starts a regular
// expression, not a division.
var regexAfter = []string{ //nolint:gochecknoglobals // a list to read
	"return", "typeof", "instanceof", "in", "of", "new", "delete", "void",
	"throw", "case", "do", "else", "yield", "await",
}

// lex reads src as JavaScript's tokens, well enough to tell code from
// comments, strings and regular expressions. It never fails: what it can't
// read it reads as punctuation.
func lex(src []byte) []token {
	l := lexer{src: src}
	l.run()

	return l.toks
}

type lexer struct {
	src  []byte
	i    int
	toks []token
	// depth counts open braces; holes are the depths at which each open
	// template literal's expression began.
	depth int
	holes []int
}

func (l *lexer) run() {
	for l.i < len(l.src) {
		c := l.src[l.i]

		if l.skip(c) {
			continue
		}

		switch {
		case c == '"' || c == '\'':
			l.str(c)
		case c == '`':
			l.i++
			l.template()
		case c == '{':
			l.depth++
			l.emit(tPunct, l.i, l.i+1)
		case c == '}':
			l.depth--
			if n := len(l.holes); n > 0 && l.holes[n-1] == l.depth {
				l.holes = l.holes[:n-1]
				l.i++
				l.template()

				continue
			}

			l.emit(tPunct, l.i, l.i+1)
		case identStart(c):
			l.ident()
		case c >= '0' && c <= '9':
			l.number()
		case c == '/' && l.regexAllowed():
			l.regex()
		case c == '?' && l.at(l.i+1) == '.' && (l.at(l.i+2) == '(' || l.at(l.i+2) == '['):
			// an optional call or index reads as a plain one
			l.i += 2
		case c == '?' && l.at(l.i+1) == '.' && !digit(l.at(l.i+2)):
			// optional chaining reads as a member's dot
			l.toks = append(l.toks, token{kind: tPunct, text: ".", off: l.i})
			l.i += 2
		default:
			l.emit(tPunct, l.i, l.i+1)
		}
	}
}

// skip skips white space or a comment at l.i, saying whether it did.
func (l *lexer) skip(c byte) bool {
	switch {
	case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
		l.i++
	case c == '/' && l.at(l.i+1) == '/':
		l.skipLine()
	case c == '/' && l.at(l.i+1) == '*':
		l.skipBlock()
	default:
		return false
	}

	return true
}

func (l *lexer) at(i int) byte {
	if i < len(l.src) {
		return l.src[i]
	}

	return 0
}

func (l *lexer) emit(k tokKind, start, end int) {
	l.toks = append(l.toks, token{kind: k, text: string(l.src[start:end]), off: start})
	l.i = end
}

func (l *lexer) skipLine() {
	for l.i < len(l.src) && l.src[l.i] != '\n' {
		l.i++
	}
}

func (l *lexer) skipBlock() {
	l.i += 2
	for l.i < len(l.src) && (l.src[l.i] != '*' || l.at(l.i+1) != '/') {
		l.i++
	}

	l.i = min(len(l.src), l.i+2)
}

func (l *lexer) str(quote byte) {
	start := l.i
	j := l.i + 1

	for j < len(l.src) && l.src[j] != quote && l.src[j] != '\n' {
		if l.src[j] == '\\' {
			j++
		}

		j++
	}

	l.emit(tString, start, min(len(l.src), j+1))
}

// template reads a template literal's text from l.i up to its end or its
// next expression, which it opens.
func (l *lexer) template() {
	start := l.i
	j := l.i

	for j < len(l.src) {
		switch {
		case l.src[j] == '\\':
			j += 2

			continue
		case l.src[j] == '`':
			l.emit(tTemplate, start, j)
			l.i = j + 1

			return
		case l.src[j] == '$' && l.at(j+1) == '{':
			l.emit(tTemplate, start, j)
			l.holes = append(l.holes, l.depth)
			l.depth++
			l.i = j + 2

			return
		}

		j++
	}

	l.emit(tTemplate, start, len(l.src))
}

func identStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '$' || c == '\\' || c >= 0x80
}

func digit(c byte) bool { return c >= '0' && c <= '9' }

func (l *lexer) ident() {
	j := l.i
	for j < len(l.src) && (identStart(l.src[j]) || digit(l.src[j])) {
		j++
	}

	l.emit(tIdent, l.i, j)
}

func (l *lexer) number() {
	j := l.i
	for j < len(l.src) && (identStart(l.src[j]) || digit(l.src[j]) || l.src[j] == '.') {
		j++
	}

	l.emit(tNumber, l.i, j)
}

// regexAllowed says whether a slash here starts a regular expression: at
// the start, after punctuation that ends no value, or after a keyword
// that takes an expression.
func (l *lexer) regexAllowed() bool {
	if len(l.toks) == 0 {
		return true
	}

	switch p := l.toks[len(l.toks)-1]; p.kind {
	case tIdent:
		return slices.Contains(regexAfter, p.text)
	case tPunct:
		return p.text != ")" && p.text != "]" && p.text != "}"
	default:
		return false
	}
}

// regex reads a regular expression and its flags, on one line. A slash
// with no end on its line is read as punctuation, so a wrong guess costs
// no more than that line.
func (l *lexer) regex() {
	class := false

	for j := l.i + 1; j < len(l.src); j++ {
		switch c := l.src[j]; {
		case c == '\n':
			l.emit(tPunct, l.i, l.i+1)

			return
		case c == '\\':
			j++
		case c == '[':
			class = true
		case c == ']':
			class = false
		case c == '/' && !class:
			end := j + 1
			for end < len(l.src) && (identStart(l.src[end]) || digit(l.src[end])) {
				end++
			}

			l.emit(tRegex, l.i, end)

			return
		}
	}

	l.emit(tPunct, l.i, l.i+1)
}
