package lint

import (
	"regexp"
	"strings"
)

// Mask returns a copy of src in which everything that is not prose is
// replaced by spaces: Pelican metadata (except Title and Summary), code
// blocks, inline code, URLs, HTML tags and comments. Newlines are kept and
// the output has the same byte length as the input, so offsets into the
// masked text are offsets into the original.
func Mask(src string) string { return mask(src, true) }

// maskKeepingURLs is Mask but leaves bare URLs in place, for finding them.
func maskKeepingURLs(src string) string { return mask(src, false) }

func mask(src string, urls bool) string {
	b := []byte(src)
	lines := splitLines(src)

	i := maskMetadata(b, lines)
	maskBlocks(b, lines[i:])

	for _, re := range inlineMasks {
		if re == bareURL && !urls {
			continue
		}
		for _, loc := range re.FindAllIndex(b, -1) {
			if strings.Contains(string(b[loc[0]:loc[1]]), "\n\n") {
				continue
			}
			blank(b, loc[0], loc[1])
		}
	}
	return string(b)
}

var bareURL = regexp.MustCompile(`https?://[^\s)>\]]+`)

var inlineMasks = []*regexp.Regexp{
	regexp.MustCompile(`(?s)<!--.*?-->`),
	regexp.MustCompile(`(?is)<(script|style|pre)\b.*?</(script|style|pre)>`),
	regexp.MustCompile("``[^`]+``"),
	regexp.MustCompile("`[^`]+`"),
	regexp.MustCompile(`(?m)^[ \t]*\[[^\]]+\]:[ \t]*\S.*$`), // reference definitions
	regexp.MustCompile(`\]\([^)\s]*(?:\s+"[^"]*")?\)`),      // link and image targets
	regexp.MustCompile(`\[\^[^\]]+\]`),                      // footnote markers
	regexp.MustCompile(`<https?://[^>]+>`),
	bareURL,
	regexp.MustCompile(`</?[a-zA-Z][^>]*>`),
	regexp.MustCompile(`\{%.*?%\}|\{\{.*?\}\}`),
}

type line struct {
	start, end int // end excludes the newline
	text       string
}

func splitLines(src string) []line {
	var out []line
	start := 0
	for i := 0; i <= len(src); i++ {
		if i == len(src) || src[i] == '\n' {
			out = append(out, line{start, i, src[start:i]})
			start = i + 1
		}
	}
	return out
}

var (
	metaKey   = regexp.MustCompile(`^([A-Za-z][\w-]*):\s?`)
	proseKeys = map[string]bool{"title": true, "summary": true}
)

// maskMetadata blanks the Pelican header, keeping the values of prose keys.
// It returns the index of the first body line.
func maskMetadata(b []byte, lines []line) int {
	if len(lines) == 0 || !metaKey.MatchString(lines[0].text) {
		return 0
	}
	keep := false
	for i, l := range lines {
		if strings.TrimSpace(l.text) == "" {
			return i
		}
		if m := metaKey.FindStringSubmatch(l.text); m != nil && !isIndented(l.text) {
			keep = proseKeys[strings.ToLower(m[1])]
			if keep {
				blank(b, l.start, l.start+len(m[0]))
				continue
			}
		}
		if !keep {
			blank(b, l.start, l.end)
		}
	}
	return len(lines)
}

var (
	fenceOpen = regexp.MustCompile("^ {0,3}(```+|~~~+)")
	listItem  = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s+`)
)

// maskBlocks blanks fenced and indented code blocks.
func maskBlocks(b []byte, lines []line) {
	fence := ""
	inList := false
	prevBlank := true
	prevCode := false
	for _, l := range lines {
		t := l.text
		if fence != "" {
			blank(b, l.start, l.end)
			if strings.HasPrefix(strings.TrimSpace(t), fence) {
				fence = ""
			}
			continue
		}
		if m := fenceOpen.FindStringSubmatch(t); m != nil {
			fence = m[1]
			blank(b, l.start, l.end)
			continue
		}
		isBlank := strings.TrimSpace(t) == ""
		switch {
		case isBlank:
		case listItem.MatchString(t):
			inList = true
		case !isIndented(t):
			inList = false
		}
		code := !isBlank && isIndented(t) && !inList && (prevBlank || prevCode)
		if code {
			blank(b, l.start, l.end)
		}
		// A blank line inside an indented block keeps the block going.
		if !isBlank {
			prevCode = code
		}
		prevBlank = isBlank
	}
}

func isIndented(s string) bool {
	return strings.HasPrefix(s, "    ") || strings.HasPrefix(s, "\t")
}

func blank(b []byte, from, to int) {
	for i := from; i < to; i++ {
		if b[i] != '\n' {
			b[i] = ' '
		}
	}
}

var quotes = []*regexp.Regexp{
	regexp.MustCompile(`(?m)^[ \t]*>.*$`),
	regexp.MustCompile(`"[^"\n]*(?:\n[^"\n]+){0,3}"|“[^”]*”`),
}

// MaskQuotes blanks blockquotes and double-quoted text in masked text.
func MaskQuotes(masked string) string {
	b := []byte(masked)
	for _, re := range quotes {
		for _, loc := range re.FindAllIndex(b, -1) {
			blank(b, loc[0], loc[1])
		}
	}
	return string(b)
}
