package testspec

import "strings"

// gitmodulePaths returns the last submodule.<name>.path value for each submodule name in a git config file, decoded
// as git decodes it: section and key names ignore case, the subsection keeps it; values honour double quotes, the
// \\ \" \n \t \b escapes and backslash-newline continuation; # and ; outside quotes start a comment; whitespace
// outside quotes is kept between value characters and trimmed at both ends. A line git would reject ends the
// parse, keeping what was read before it: a submodule missed that way is scanned, never hidden.
func gitmodulePaths(src string) map[string]string {
	paths := map[string]string{}
	inSubmodule, name := false, ""
	i := 0
	for i < len(src) {
		i = skipSpace(src, i)
		if i >= len(src) {
			break
		}
		switch c := src[i]; {
		case c == '\n':
			i++
			continue
		case c == '#' || c == ';':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		case c == '[':
			section, sub, hasSub, next, ok := parseGitSection(src, i+1)
			if !ok {
				return paths
			}
			inSubmodule, name, i = strings.EqualFold(section, "submodule") && hasSub, sub, next
			continue
		}
		start := i
		for i < len(src) && (isAlnum(src[i]) || src[i] == '-') {
			i++
		}
		key := src[start:i]
		if key == "" || !isAlpha(key[0]) {
			return paths
		}
		i = skipSpace(src, i)
		if i >= len(src) || src[i] == '\n' || src[i] == '#' || src[i] == ';' {
			continue // a bare key is boolean true, never a path
		}
		if src[i] != '=' {
			return paths
		}
		value, next, ok := parseGitValue(src, i+1)
		if !ok {
			return paths
		}
		i = next
		if inSubmodule && strings.EqualFold(key, "path") {
			paths[name] = value
		}
	}
	return paths
}

// parseGitSection reads a header after its "[": `section`, `section "sub"` or the older `section.sub`, whose
// subsection git lowercases. It returns the index after "]".
func parseGitSection(src string, i int) (section, sub string, hasSub bool, next int, ok bool) {
	start := i
	for i < len(src) && (isAlnum(src[i]) || src[i] == '-' || src[i] == '.') {
		i++
	}
	section = src[start:i]
	if dot := strings.IndexByte(section, '.'); dot >= 0 {
		section, sub, hasSub = section[:dot], strings.ToLower(section[dot+1:]), true
	}
	if i < len(src) && (src[i] == ' ' || src[i] == '\t' || src[i] == '\r') && !hasSub {
		i = skipSpace(src, i)
		if i >= len(src) || src[i] != '"' {
			return "", "", false, 0, false
		}
		var b strings.Builder
		for i++; ; i++ {
			if i >= len(src) || src[i] == '\n' {
				return "", "", false, 0, false
			}
			if src[i] == '"' {
				i++
				break
			}
			if src[i] == '\\' {
				i++
				if i >= len(src) || src[i] == '\n' {
					return "", "", false, 0, false
				}
			}
			b.WriteByte(src[i])
		}
		sub, hasSub = b.String(), true
	}
	if i >= len(src) || src[i] != ']' {
		return "", "", false, 0, false
	}
	return section, sub, hasSub, i + 1, true
}

// parseGitValue reads a value after its "=" up to the end of its logical line and returns the index after it.
func parseGitValue(src string, i int) (string, int, bool) {
	var b strings.Builder
	var pending []byte // whitespace outside quotes, kept only when more value follows
	quote, comment := false, false
	for ; i < len(src); i++ {
		c := src[i]
		if c == '\n' {
			if quote {
				return "", 0, false
			}
			return b.String(), i + 1, true
		}
		if comment {
			continue
		}
		if !quote && (c == ' ' || c == '\t' || c == '\r') {
			if b.Len() > 0 {
				pending = append(pending, c)
			}
			continue
		}
		if !quote && (c == '#' || c == ';') {
			comment = true
			continue
		}
		b.Write(pending)
		pending = pending[:0]
		switch c {
		case '"':
			quote = !quote
		case '\\':
			i++
			if i >= len(src) { // git reads end of file as a newline, so this continues into nothing
				return b.String(), i, !quote
			}
			if src[i] == '\r' && i+1 < len(src) && src[i+1] == '\n' {
				i++ // git reads CRLF as a newline, so this is a continuation too
			}
			switch src[i] {
			case '\n':
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'b':
				b.WriteByte('\b')
			case '\\', '"':
				b.WriteByte(src[i])
			default:
				return "", 0, false
			}
		default:
			b.WriteByte(c)
		}
	}
	if quote {
		return "", 0, false
	}
	return b.String(), i, true
}

func skipSpace(src string, i int) int {
	for i < len(src) && (src[i] == ' ' || src[i] == '\t' || src[i] == '\r') {
		i++
	}
	return i
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isAlnum(c byte) bool { return isAlpha(c) || c >= '0' && c <= '9' }
