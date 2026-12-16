// Package lint checks blog posts written in Markdown for recurring grammar,
// spelling and style mistakes.
package lint

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type Severity int

const (
	Error Severity = iota + 1
	Warning
	Info
	Hint
)

func (s Severity) String() string {
	switch s {
	case Error:
		return "error"
	case Warning:
		return "warning"
	case Info:
		return "info"
	default:
		return "hint"
	}
}

func (s Severity) MarshalJSON() ([]byte, error) { return json.Marshal(s.String()) }

type Tier string

const (
	Core   Tier = ""
	Style  Tier = "style"  // house-style choices rather than mistakes
	Habits Tier = "habits" // things I tend to cut when editing a draft
)

// Rule is a single check. Check receives masked text, where everything that
// is not prose has been replaced by spaces.
type Rule struct {
	ID          string
	Severity    Severity
	Description string
	// SkipQuotes also hides blockquotes and "quoted text", for rules
	// that should not correct other people's words.
	SkipQuotes bool
	// Raw rules get the original source instead of masked text.
	Raw bool
	// Tier groups opt-in rules. Rules with no tier always run; the others
	// only run when their tier is asked for.
	Tier  Tier
	Check func(text string) []Finding
}

// Finding is a byte range in the text with a message. Severity, when set,
// overrides the rule's.
type Finding struct {
	Start, End int
	Message    string
	Severity   Severity
}

// Diagnostic is a finding resolved to a position. Lines and columns are
// 1-based; columns count bytes and EndCol is exclusive.
type Diagnostic struct {
	Rule     string   `json:"rule"`
	Severity Severity `json:"severity"`
	Line     int      `json:"line"`
	Col      int      `json:"col"`
	EndLine  int      `json:"end_line"`
	EndCol   int      `json:"end_col"`
	Message  string   `json:"message"`
	Text     string   `json:"text"`
}

func (d Diagnostic) String() string {
	return fmt.Sprintf("%d:%d: %s %s: %s", d.Line, d.Col, d.Severity, d.Rule, d.Message)
}

// Lint runs rules over a Markdown document.
func Lint(src string, rules []Rule) []Diagnostic {
	masked := Mask(src)
	unquoted := MaskQuotes(masked)
	idx := newLineIndex(src)
	dis := parseDirectives(src, idx)

	var out []Diagnostic
	for _, r := range rules {
		if dis.file[r.ID] || dis.file[""] {
			continue
		}
		text := masked
		switch {
		case r.Raw:
			text = src
		case r.SkipQuotes:
			text = unquoted
		}
		for _, f := range r.Check(text) {
			line, col := idx.pos(f.Start)
			if dis.disabled(line, r.ID) {
				continue
			}
			endLine, endCol := idx.pos(f.End)
			sev := r.Severity
			if f.Severity != 0 {
				sev = f.Severity
			}
			out = append(out, Diagnostic{
				Rule:     r.ID,
				Severity: sev,
				Line:     line,
				Col:      col,
				EndLine:  endLine,
				EndCol:   endCol,
				Message:  f.Message,
				Text:     collapse(src[f.Start:f.End]),
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Col < out[j].Col
	})
	return out
}

type lineIndex []int // byte offset of the start of each line

func newLineIndex(src string) lineIndex {
	idx := lineIndex{0}
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			idx = append(idx, i+1)
		}
	}
	return idx
}

func (idx lineIndex) pos(off int) (line, col int) {
	i := sort.Search(len(idx), func(i int) bool { return idx[i] > off }) - 1
	return i + 1, off - idx[i] + 1
}

// Directives turn rules off. They can be HTML comments, which end up in the
// page source, or Markdown link-reference comments, which Python-Markdown
// strips from the output entirely:
//
//	[//]: # (bloglint-disable-file [rule,...])
//	[//]: # (bloglint-disable-next-paragraph [rule,...])
//	[//]: # (bloglint-disable-next-line [rule,...])
//	<!-- bloglint-disable-line [rule,...] -->
//
// With no rules listed, every rule is disabled. A [//]: # comment must sit on
// its own line, and in the middle of a paragraph it splits the paragraph in
// two, so put it above the paragraph with disable-next-paragraph.
var directive = regexp.MustCompile(`(?m)(?:<!--|^[ \t]*\[//\]:[ \t]*#[ \t]*\()\s*bloglint-disable-(file|line|next-line|next-paragraph)\b([^>)]*?)\s*(?:-->|\))`)

type directives struct {
	file  map[string]bool
	lines map[int]map[string]bool
}

func parseDirectives(src string, idx lineIndex) directives {
	d := directives{file: map[string]bool{}, lines: map[int]map[string]bool{}}
	for _, m := range directive.FindAllStringSubmatchIndex(src, -1) {
		kind := src[m[2]:m[3]]
		ids := strings.FieldsFunc(src[m[4]:m[5]], func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
		if len(ids) == 0 {
			ids = []string{""}
		}
		line, _ := idx.pos(m[0])
		var lines []int
		switch kind {
		case "file":
			for _, id := range ids {
				d.file[id] = true
			}
			continue
		case "line":
			lines = []int{line}
		case "next-line":
			lines = []int{line + 1}
		case "next-paragraph":
			lines = nextParagraph(src, idx, line)
		}
		for _, l := range lines {
			if d.lines[l] == nil {
				d.lines[l] = map[string]bool{}
			}
			for _, id := range ids {
				d.lines[l][id] = true
			}
		}
	}
	return d
}

// nextParagraph returns the line numbers of the paragraph after line,
// skipping blank lines in between.
func nextParagraph(src string, idx lineIndex, line int) []int {
	text := func(l int) string {
		if l > len(idx) {
			return ""
		}
		end := len(src)
		if l < len(idx) {
			end = idx[l] - 1
		}
		return strings.TrimSpace(src[idx[l-1]:end])
	}
	l := line + 1
	for l <= len(idx) && text(l) == "" {
		l++
	}
	var lines []int
	for ; l <= len(idx) && text(l) != ""; l++ {
		lines = append(lines, l)
	}
	return lines
}

func (d directives) disabled(line int, id string) bool {
	l := d.lines[line]
	return l[""] || l[id]
}

var space = regexp.MustCompile(`\s+`)

func collapse(s string) string { return space.ReplaceAllString(s, " ") }
