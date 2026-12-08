package testspec

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Java test discovery is a Go-native lexer, not a Java parser (java-osh-1 design D2): it tokenises comments,
// literals, annotations and braces well enough to find annotated test methods without a JDK. Unicode escapes
// (\u000a inside a comment) are not decoded, a documented limit.

type javaKind int

const (
	javaIdent javaKind = iota
	javaPunct
	javaLiteral
	javaLineComment
	javaBlockComment
)

// javaToken positions come in two coordinates (#11, review rounds 1 and 2): line and end count LF only, as git's
// hunks do, for reported positions and --base scoping; pline and pend count Java's line terminators (CR, LF, CRLF;
// JLS 3.4), for deciding which comments sit directly above a test or trail code on its line.
type javaToken struct {
	kind        javaKind
	text        string
	line, end   int
	pline, pend int
}

// javaTestAnnotations are the last name segments of the JUnit 4 and JUnit 5 annotations that mark a test method.
var javaTestAnnotations = map[string]bool{
	"Test":              true,
	"ParameterizedTest": true,
	"RepeatedTest":      true,
	"TestFactory":       true,
	"TestTemplate":      true,
}

func scanJava(root, rel string) []declaration {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return []declaration{{File: rel, Line: 1, Error: "read Java: " + err.Error()}}
	}
	return scanJavaSource(rel, data)
}

// scanJavaSource selects methods whose annotation stack holds a JUnit test annotation and attaches the contiguous
// comment and annotation run above them, as scanRustSource does for Rust. Unsupported forms fail closed.
func scanJavaSource(rel string, data []byte) []declaration {
	toks, err := lexJava(data)
	if err != nil {
		return []declaration{{File: rel, Line: err.line, Error: "parse Java: " + err.msg}}
	}
	type runElem struct {
		tok  javaToken
		test bool
	}
	var out []declaration
	var run []runElem
	var types []string // one entry per open brace: the type it opens, or ""
	pendingType := ""
	lastCode := 0 // end line of the last code token, to drop trailing comments
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.kind == javaLineComment || t.kind == javaBlockComment {
			if len(run) == 0 && t.pline == lastCode {
				continue
			}
			run = append(run, runElem{tok: t})
			continue
		}
		if t.kind == javaPunct && t.text == "@" {
			if n := nextJavaCode(toks, i); n < len(toks) && toks[n].text == "interface" {
				// An annotation type declaration (@interface): its annotations are meta-annotations, not tests,
				// so a composed annotation's definition is neither discovered nor rejected.
				run = nil
				lastCode = t.pend
				continue
			}
			k, last, ok := javaAnnotation(toks, i)
			if !ok {
				return []declaration{{File: rel, Line: t.line, Error: "parse Java: unterminated annotation"}}
			}
			ann := javaToken{kind: javaPunct, text: "@", line: t.line, end: toks[k].end, pline: t.pline, pend: toks[k].pend}
			run = append(run, runElem{tok: ann, test: javaTestAnnotations[last]})
			i = k
			continue
		}
		if t.kind == javaIdent && javaModifiers[t.text] {
			// Modifiers may sit before, between or after annotations; they keep the run, and its comments, open.
			run = append(run, runElem{tok: t})
			lastCode = t.pend
			continue
		}
		isTest := false
		for _, e := range run {
			isTest = isTest || e.test
		}
		if isTest {
			d := javaTestMethod(rel, toks, i, types)
			for _, e := range run { // the first annotation, so editing only an annotation touches the test
				if e.tok.text == "@" {
					d.Start = e.tok.line
					break
				}
			}
			if d.Error == "" {
				prev := t.pline
				for k := len(run) - 1; k >= 0; k-- {
					e := run[k].tok
					if e.pend+1 < prev {
						break
					}
					if e.kind == javaLineComment || e.kind == javaBlockComment {
						d.Comments = append(d.Comments, comment{e.line, e.text}) // collected bottom-up, reversed below
					}
					prev = e.pline
				}
				slices.Reverse(d.Comments)
			}
			out = append(out, d)
		}
		run = nil
		switch {
		case t.kind == javaIdent && (t.text == "class" || t.text == "interface" || t.text == "enum" || t.text == "record"):
			if i+1 < len(toks) && toks[i+1].kind == javaIdent { // Foo.class is followed by punctuation, never a name
				pendingType = toks[i+1].text
			}
		case t.kind == javaPunct && t.text == "{":
			types = append(types, pendingType)
			pendingType = ""
		case t.kind == javaPunct && t.text == "}":
			if len(types) == 0 {
				return []declaration{{File: rel, Line: t.line, Error: "parse Java: unbalanced closing brace"}}
			}
			types = types[:len(types)-1]
		case t.kind == javaPunct && t.text == ";":
			pendingType = ""
		}
		lastCode = t.pend
	}
	if len(types) > 0 {
		return []declaration{{File: rel, Line: 1, Error: "parse Java: unclosed brace"}}
	}
	for _, e := range run {
		if e.test {
			return append(out, declaration{File: rel, Line: e.tok.line, Error: "test annotation is not on a method"})
		}
	}
	return out
}

// javaModifiers are the modifier keywords that may sit among a member's annotations.
var javaModifiers = map[string]bool{
	"public": true, "protected": true, "private": true, "static": true, "final": true, "abstract": true,
	"synchronized": true, "native": true, "strictfp": true, "transient": true, "volatile": true, "default": true,
}

// nextJavaCode returns the index of the first non-comment token after k, or len(toks).
func nextJavaCode(toks []javaToken, k int) int {
	k++
	for k < len(toks) && (toks[k].kind == javaLineComment || toks[k].kind == javaBlockComment) {
		k++
	}
	return k
}

// prevJavaCode returns the index of the last non-comment token before k, or -1.
func prevJavaCode(toks []javaToken, k int) int {
	k--
	for k >= 0 && (toks[k].kind == javaLineComment || toks[k].kind == javaBlockComment) {
		k--
	}
	return k
}

// javaAnnotation reads the annotation whose "@" is toks[i]: a dotted name and an optional argument list, with
// comments allowed between any of its tokens. It returns the index of its last token and the name's last segment.
func javaAnnotation(toks []javaToken, i int) (end int, last string, ok bool) {
	k := nextJavaCode(toks, i)
	if k >= len(toks) || toks[k].kind != javaIdent {
		return 0, "", false
	}
	last = toks[k].text
	for {
		dot := nextJavaCode(toks, k)
		if dot >= len(toks) || toks[dot].text != "." {
			break
		}
		name := nextJavaCode(toks, dot)
		if name >= len(toks) || toks[name].kind != javaIdent {
			return 0, "", false
		}
		k, last = name, toks[name].text
	}
	if open := nextJavaCode(toks, k); open < len(toks) && toks[open].kind == javaPunct && toks[open].text == "(" {
		k = matchJava(toks, open, "(", ")")
		if k < 0 {
			return 0, "", false
		}
	}
	return k, last, true
}

// javaTestMethod reads the member starting at toks[i], which follows a test annotation: modifiers, type parameters
// and a return type, then the method name before "(", then a body. Name is Class.method, nested classes joined.
func javaTestMethod(rel string, toks []javaToken, i int, types []string) declaration {
	d := declaration{File: rel, Line: toks[i].line}
	open, name := -1, -1
	for k := i; k < len(toks); k++ {
		if toks[k].kind == javaIdent {
			name = k
		}
		if toks[k].kind != javaPunct {
			continue
		}
		if toks[k].text == "@" { // a type annotation in the return type: its arguments are not the parameter list
			end, _, ok := javaAnnotation(toks, k)
			if !ok {
				break
			}
			k, name = end, -1
			continue
		}
		if toks[k].text == "(" {
			if name == prevJavaCode(toks, k) {
				open = k
			}
			break
		}
		if toks[k].text == "{" || toks[k].text == ";" || toks[k].text == "=" {
			break
		}
	}
	if open < 0 || name < 0 {
		d.Error = "test annotation is not on a method"
		return d
	}
	var path []string
	for _, name := range types {
		if name != "" {
			path = append(path, name)
		}
	}
	d.Name = strings.Join(append(path, toks[name].text), ".")
	closeAt := matchJava(toks, open, "(", ")")
	if closeAt < 0 {
		d.Error = d.Name + ": unterminated parameter list"
		return d
	}
	for k := closeAt + 1; k < len(toks); k++ {
		if toks[k].kind != javaPunct {
			continue
		}
		switch toks[k].text {
		case ";":
			d.Error = d.Name + ": test method has no body"
			return d
		case "{":
			end := matchJava(toks, k, "{", "}")
			if end < 0 {
				d.Error = d.Name + ": unclosed test method body"
				return d
			}
			d.End = toks[end].end
			return d
		}
	}
	d.Error = d.Name + ": test method has no body"
	return d
}

// matchJava returns the index of the punct closing the one at toks[open], or -1.
func matchJava(toks []javaToken, open int, left, right string) int {
	depth := 0
	for k := open; k < len(toks); k++ {
		if toks[k].kind != javaPunct {
			continue
		}
		switch toks[k].text {
		case left:
			depth++
		case right:
			depth--
			if depth == 0 {
				return k
			}
		}
	}
	return -1
}

type javaLexError struct {
	line int
	msg  string
}

func lexJava(data []byte) ([]javaToken, *javaLexError) {
	src := string(data)
	var toks []javaToken
	line, pline := 1, 1
	i := 0
	advance := func(end int) {
		pline += strings.Count(src[i:end], "\n") + strings.Count(src[i:end], "\r") - strings.Count(src[i:end], "\r\n")
		// Positions count LF only, as git's hunks and the Go and Rust scanners do, so --base scoping compares like
		// with like; a lone CR still ends a // comment below (#11, review round 1).
		line += strings.Count(src[i:end], "\n")
		i = end
	}
	fail := func(startLine int, what string) *javaLexError {
		return &javaLexError{startLine, "unterminated " + what}
	}
	for i < len(src) {
		c := src[i]
		start, startLine, startP := i, line, pline
		switch {
		case c == '\r' && strings.HasPrefix(src[i:], "\r\n"): // one terminator, so pline counts it once
			advance(i + 2)
		case c == '\n' || c == ' ' || c == '\t' || c == '\r' || c == '\f':
			advance(i + 1)
		case strings.HasPrefix(src[i:], "//"):
			// CR, LF and CRLF all end a line in Java (JLS 3.4); javac ends a comment at a lone CR too, so an uncited
			// test after one must stay visible (#11).
			end := strings.IndexAny(src[i:], "\r\n")
			if end < 0 {
				end = len(src) - i
			}
			toks = append(toks, javaToken{javaLineComment, strings.TrimRight(src[i:i+end], "\r"), line, line, pline, pline})
			i += end
		case strings.HasPrefix(src[i:], "/*"): // Java block comments do not nest
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return nil, fail(startLine, "block comment")
			}
			advance(i + 2 + end + 2)
			toks = append(toks, javaToken{javaBlockComment, src[start:i], startLine, line, startP, pline})
		case strings.HasPrefix(src[i:], `"""`):
			k, ok := javaTextBlockEnd(src, i+3)
			if !ok {
				return nil, fail(startLine, "text block")
			}
			advance(k)
			toks = append(toks, javaToken{javaLiteral, src[start:k], startLine, line, startP, pline})
		case c == '"' || c == '\'':
			k, ok := javaQuotedEnd(src, i+1, c)
			if !ok {
				if c == '"' {
					return nil, fail(startLine, "string")
				}
				return nil, fail(startLine, "character literal")
			}
			advance(k)
			toks = append(toks, javaToken{javaLiteral, src[start:k], startLine, line, startP, pline})
		case c == '_' || c == '$' || c >= 0x80 || unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c)):
			// javac drops identifier-ignorable characters from identifiers, so @Te<U+200C>st is @Test (#11).
			k := i
			var name strings.Builder
			for k < len(src) {
				r, size := utf8.DecodeRuneInString(src[k:])
				ignorable := k > i && javaIdentifierIgnorable(r)
				if !ignorable && r != '_' && r != '$' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					break
				}
				if !ignorable {
					name.WriteString(src[k : k+size])
				}
				k += size
			}
			if k == i { // a non-identifier rune
				_, size := utf8.DecodeRuneInString(src[i:])
				k = i + size
				toks = append(toks, javaToken{javaPunct, src[i:k], line, line, pline, pline})
				i = k
				continue
			}
			toks = append(toks, javaToken{javaIdent, name.String(), line, line, pline, pline})
			i = k
		default:
			toks = append(toks, javaToken{javaPunct, string(c), line, line, pline, pline})
			i++
		}
	}
	return toks, nil
}

// javaIdentifierIgnorable reports what Java's Character.isIdentifierIgnorable does: the ISO control characters
// that are not whitespace, and every format (Cf) character.
func javaIdentifierIgnorable(r rune) bool {
	return r <= 0x08 || (r >= 0x0e && r <= 0x1b) || (r >= 0x7f && r <= 0x9f) || unicode.Is(unicode.Cf, r)
}

// javaQuotedEnd returns the index after the quote closing a string or character literal that opened before i.
// Neither may span a line.
func javaQuotedEnd(src string, i int, quote byte) (int, bool) {
	for i < len(src) {
		switch src[i] {
		case '\\':
			// An escape never continues an ordinary literal onto the next line (JLS 3.10.5), so a terminator after
			// the backslash fails closed like a bare one (#11, review round 1).
			if i+1 < len(src) && (src[i+1] == '\n' || src[i+1] == '\r') {
				return 0, false
			}
			i += 2
		case '\n', '\r':
			return 0, false
		case quote:
			return i + 1, true
		default:
			i++
		}
	}
	return 0, false
}

// javaTextBlockEnd returns the index after the """ closing a text block whose content starts at i.
func javaTextBlockEnd(src string, i int) (int, bool) {
	for i < len(src) {
		if src[i] == '\\' {
			i += 2
			continue
		}
		if strings.HasPrefix(src[i:], `"""`) {
			return i + 3, true
		}
		i++
	}
	return 0, false
}
