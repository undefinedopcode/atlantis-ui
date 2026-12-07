package ui

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A small highlighter: keywords, strings, comments, numbers and calls,
// for the common languages, line by line with block comments and long
// strings carried across lines. Not a parser: good enough to read by.

// SpanKind is what a stretch of code is.
type SpanKind uint8

const (
	SpanPlain SpanKind = iota
	SpanKeyword
	SpanString
	SpanComment
	SpanNumber
	SpanCall
	SpanType
	SpanPunct
	SpanHeading // markdown
)

// Span is a stretch of a line: bytes Start to End.
type Span struct {
	Start, End int
	Kind       SpanKind
}

type lang struct {
	keywords   map[string]bool
	types      map[string]bool
	line       []string    // line comment starts
	block      [][2]string // block comment start, end
	quotes     string      // string quotes
	rawQuotes  string      // quotes with no escapes, may span lines (` in Go)
	longString [][2]string // [[ ]] and """ """
	keys       bool        // JSON/YAML/TOML: the key before : or = is a keyword
}

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var langs = map[string]*lang{
	"go": {keywords: words("break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var nil true false iota"),
		types: words("bool byte complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr any comparable"),
		line:  []string{"//"}, block: [][2]string{{"/*", "*/"}}, quotes: `"'`, rawQuotes: "`"},
	"lua": {keywords: words("and break do else elseif end false for function goto if in local nil not or repeat return then true until while"),
		line: []string{"--"}, block: [][2]string{{"--[[", "]]"}}, quotes: `"'`, longString: [][2]string{{"[[", "]]"}}},
	"python": {keywords: words("False None True and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield self"),
		types: words("int float str bool list dict set tuple bytes object"),
		line:  []string{"#"}, quotes: `"'`, longString: [][2]string{{`"""`, `"""`}, {`'''`, `'''`}}},
	"js": {keywords: words("async await break case catch class const continue debugger default delete do else export extends false finally for from function if import in instanceof let new null of return static super switch this throw true try typeof undefined var void while with yield interface type enum implements readonly"),
		types: words("string number boolean any unknown never void object"),
		line:  []string{"//"}, block: [][2]string{{"/*", "*/"}}, quotes: `"'`, rawQuotes: "`"},
	"rust": {keywords: words("as async await break const continue crate dyn else enum extern false fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait true type unsafe use where while"),
		types: words("i8 i16 i32 i64 i128 isize u8 u16 u32 u64 u128 usize f32 f64 bool char str String Vec Option Result Box"),
		line:  []string{"//"}, block: [][2]string{{"/*", "*/"}}, quotes: `"`},
	"c": {keywords: words("auto break case const continue default do else enum extern for goto if inline register return sizeof static struct switch typedef union volatile while class namespace template typename public private protected virtual override new delete this nullptr true false using #include #define #if #ifdef #ifndef #endif #else #pragma"),
		types: words("void char short int long float double signed unsigned bool size_t int8_t int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t auto std string"),
		line:  []string{"//"}, block: [][2]string{{"/*", "*/"}}, quotes: `"'`},
	"sh": {keywords: words("if then else elif fi for while until do done case esac in function return local export readonly set unset shift exit echo cd source"),
		line: []string{"#"}, quotes: `"'`},
	"json":     {keywords: words("true false null"), quotes: `"`, keys: true},
	"yaml":     {keywords: words("true false null yes no on off"), line: []string{"#"}, quotes: `"'`, keys: true},
	"toml":     {keywords: words("true false"), line: []string{"#"}, quotes: `"'`, keys: true, longString: [][2]string{{`"""`, `"""`}}},
	"markdown": {},
}

// LanguageOf is the language a file name's extension says, or "".
func LanguageOf(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".go":
		return "go"
	case ".lua":
		return "lua"
	case ".py":
		return "python"
	case ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx":
		return "js"
	case ".rs":
		return "rust"
	case ".c", ".h", ".cc", ".cpp", ".hpp", ".cxx", ".m":
		return "c"
	case ".sh", ".bash", ".zsh":
		return "sh"
	case ".json":
		return "json"
	case ".yaml", ".yml":
		return "yaml"
	case ".toml":
		return "toml"
	case ".md", ".markdown":
		return "markdown"
	case ".diff", ".patch":
		return "diff"
	}
	switch filepath.Base(name) {
	case "Makefile", "makefile", "Dockerfile":
		return "sh"
	}
	return ""
}

// highlighter carries a block comment or long string across lines.
type highlighter struct {
	l     *lang
	name  string
	until string   // what ends the open block, if one is open
	kind  SpanKind // the open block's
}

func newHighlighter(language string) *highlighter {
	l := langs[language]
	if language == "javascript" || language == "typescript" || language == "ts" {
		l = langs["js"]
	}
	if language == "cpp" || language == "c++" {
		l = langs["c"]
	}
	if language == "bash" || language == "shell" || language == "zsh" {
		l = langs["sh"]
	}
	return &highlighter{l: l, name: language}
}

// line gives one line's spans (only those not plain).
func (h *highlighter) line(s string) []Span {
	if h.l == nil {
		return nil
	}
	if h.name == "markdown" {
		return markdownLine(s)
	}
	l := h.l
	var out []Span
	i := 0
	if h.until != "" { // inside a block from an earlier line
		j := strings.Index(s, h.until)
		if j < 0 {
			return []Span{{0, len(s), h.kind}}
		}
		out = append(out, Span{0, j + len(h.until), h.kind})
		i = j + len(h.until)
		h.until = ""
	}
	for i < len(s) {
		rest := s[i:]
		// Block comments and long strings (before line comments: --[[).
		opened := false
		for _, b := range l.block {
			if strings.HasPrefix(rest, b[0]) {
				if j := strings.Index(rest[len(b[0]):], b[1]); j >= 0 {
					end := i + len(b[0]) + j + len(b[1])
					out = append(out, Span{i, end, SpanComment})
					i = end
				} else {
					out = append(out, Span{i, len(s), SpanComment})
					h.until, h.kind, i = b[1], SpanComment, len(s)
				}
				opened = true
				break
			}
		}
		if opened {
			continue
		}
		for _, b := range l.longString {
			if strings.HasPrefix(rest, b[0]) {
				if j := strings.Index(rest[len(b[0]):], b[1]); j >= 0 {
					end := i + len(b[0]) + j + len(b[1])
					out = append(out, Span{i, end, SpanString})
					i = end
				} else {
					out = append(out, Span{i, len(s), SpanString})
					h.until, h.kind, i = b[1], SpanString, len(s)
				}
				opened = true
				break
			}
		}
		if opened {
			continue
		}
		comment := false
		for _, c := range l.line {
			if strings.HasPrefix(rest, c) && (c != "#" || i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
				out = append(out, Span{i, len(s), SpanComment})
				i, comment = len(s), true
				break
			}
		}
		if comment {
			break
		}
		c := s[i]
		switch {
		case strings.IndexByte(l.rawQuotes, c) >= 0:
			j := strings.IndexByte(s[i+1:], c)
			if j < 0 {
				out = append(out, Span{i, len(s), SpanString})
				h.until, h.kind, i = string(c), SpanString, len(s)
				continue
			}
			out = append(out, Span{i, i + 2 + j, SpanString})
			i += 2 + j
		case strings.IndexByte(l.quotes, c) >= 0:
			j := i + 1
			for j < len(s) && s[j] != c {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			end := min(j+1, len(s))
			kind := SpanString
			if l.keys && keyFollows(s[end:]) {
				kind = SpanKeyword
			}
			out = append(out, Span{i, end, kind})
			i = end
		case c >= '0' && c <= '9' || c == '.' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9':
			j := i + 1
			for j < len(s) && (isWordByte(s[j]) || s[j] == '.') {
				j++
			}
			if i == 0 || !isWordByte(s[i-1]) {
				out = append(out, Span{i, j, SpanNumber})
			}
			i = j
		case isWordStart(s, i):
			j := i
			for j < len(s) {
				r, n := utf8.DecodeRuneInString(s[j:])
				if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || (r == '#' && j == i)) {
					break
				}
				j += n
			}
			w := s[i:j]
			switch {
			case l.keywords[w]:
				out = append(out, Span{i, j, SpanKeyword})
			case l.types[w]:
				out = append(out, Span{i, j, SpanType})
			case l.keys && keyFollows(s[j:]) && strings.TrimSpace(s[:i]) == "" || l.keys && keyFollows(s[j:]) && strings.HasSuffix(strings.TrimSpace(s[:i]), "-"):
				out = append(out, Span{i, j, SpanKeyword})
			case j < len(s) && s[j] == '(':
				out = append(out, Span{i, j, SpanCall})
			case unicode.IsUpper(rune(w[0])) && (h.name == "go" || h.name == "rust" || h.name == "js"):
				out = append(out, Span{i, j, SpanType})
			}
			i = j
		default:
			_, n := utf8.DecodeRuneInString(rest)
			i += n
		}
	}
	return out
}

func keyFollows(s string) bool {
	s = strings.TrimLeft(s, " \t")
	return strings.HasPrefix(s, ":") || strings.HasPrefix(s, "=")
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isWordStart(s string, i int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:])
	return unicode.IsLetter(r) || r == '_' || r == '#' && i == strings.IndexFunc(s, func(r rune) bool { return r != ' ' && r != '\t' })
}

// markdownLine: headings, code, emphasis markers, links, list bullets.
func markdownLine(s string) []Span {
	t := strings.TrimLeft(s, " ")
	switch {
	case strings.HasPrefix(t, "#"):
		return []Span{{0, len(s), SpanHeading}}
	case strings.HasPrefix(t, "```"), strings.HasPrefix(s, "    "):
		return []Span{{0, len(s), SpanString}}
	case strings.HasPrefix(t, ">"):
		return []Span{{0, len(s), SpanComment}}
	}
	var out []Span
	if p := len(s) - len(t); strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
		out = append(out, Span{p, p + 1, SpanKeyword})
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '`':
			if j := strings.IndexByte(s[i+1:], '`'); j >= 0 {
				out = append(out, Span{i, i + 2 + j, SpanString})
				i += 1 + j
			}
		case '[':
			if j := strings.Index(s[i:], "]("); j > 0 {
				if k := strings.IndexByte(s[i+j:], ')'); k > 0 {
					out = append(out, Span{i, i + j + k + 1, SpanCall})
					i += j + k
				}
			}
		}
	}
	return out
}
