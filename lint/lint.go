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
	// Tier groups opt-in rules. Rules with no tier always run; the others
	// only run when their tier is asked for.
	Tier  Tier
	Check func(text string) []Finding
}

// Finding is a byte range in the text with a message.
type Finding struct {
	Start, End int
	Message    string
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
		if r.SkipQuotes {
			text = unquoted
		}
		for _, f := range r.Check(text) {
			line, col := idx.pos(f.Start)
			if dis.disabled(line, r.ID) {
				continue
			}
			endLine, endCol := idx.pos(f.End)
			out = append(out, Diagnostic{
				Rule:     r.ID,
				Severity: r.Severity,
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

// Directives are HTML comments, which Markdown does not render:
//
//	<!-- bloglint-disable-file [rule,...] -->
//	<!-- bloglint-disable-line [rule,...] -->
//	<!-- bloglint-disable-next-line [rule,...] -->
//
// With no rules listed, every rule is disabled.
var directive = regexp.MustCompile(`<!--\s*bloglint-disable-(file|line|next-line)\b([^>]*?)\s*-->`)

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
		switch kind {
		case "next-line":
			line++
		case "file":
			for _, id := range ids {
				d.file[id] = true
			}
			continue
		}
		if d.lines[line] == nil {
			d.lines[line] = map[string]bool{}
		}
		for _, id := range ids {
			d.lines[line][id] = true
		}
	}
	return d
}

func (d directives) disabled(line int, id string) bool {
	l := d.lines[line]
	return l[""] || l[id]
}

var space = regexp.MustCompile(`\s+`)

func collapse(s string) string { return space.ReplaceAllString(s, " ") }
