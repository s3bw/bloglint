package lint

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ConfigFile is looked for in a post's directory and each directory above.
const ConfigFile = "bloglint.json"

// Config lists the categories and tags a blog allows.
type Config struct {
	Categories []string `json:"categories"`
	Tags       []string `json:"tags"`
}

// FindConfig loads the nearest bloglint.json at or above dir. It returns nil
// when there isn't one.
func FindConfig(dir string) (*Config, string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, "", err
	}
	for {
		path := filepath.Join(dir, ConfigFile)
		b, err := os.ReadFile(path)
		if err == nil {
			var c Config
			if err := json.Unmarshal(b, &c); err != nil {
				return nil, path, fmt.Errorf("%s: %w", path, err)
			}
			return &c, path, nil
		}
		if !os.IsNotExist(err) {
			return nil, path, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, "", nil
		}
		dir = parent
	}
}

// MetadataRules checks a post's Category and Tags against cfg. They are
// empty without a config, apart from the checks that need no vocabulary.
func MetadataRules(cfg *Config) []Rule {
	if cfg == nil {
		cfg = &Config{}
	}
	return []Rule{
		{
			ID: "category", Severity: Error, Raw: true,
			Description: "Category is one of the categories in bloglint.json",
			Check:       func(src string) []Finding { return checkCategory(src, cfg.Categories) },
		},
		{
			ID: "tags", Severity: Warning, Raw: true,
			Description: "Tags are lowercase, hyphenated and listed in bloglint.json",
			Check:       func(src string) []Finding { return checkTags(src, cfg.Tags) },
		},
	}
}

var metaField = regexp.MustCompile(`(?m)^(Category|Tags):[ \t]*(.*?)[ \t]*$`)

// header returns the Pelican header: the lines before the first blank line,
// when the file starts with one.
func header(src string) string {
	if !metaKey.MatchString(src) {
		return ""
	}
	if i := strings.Index(src, "\n\n"); i >= 0 {
		return src[:i]
	}
	return src
}

func field(src, name string) (value string, start int, ok bool) {
	for _, m := range metaField.FindAllStringSubmatchIndex(header(src), -1) {
		if src[m[2]:m[3]] == name {
			return src[m[4]:m[5]], m[4], true
		}
	}
	return "", 0, false
}

func checkCategory(src string, allowed []string) []Finding {
	if header(src) == "" {
		return nil
	}
	value, start, ok := field(src, "Category")
	if !ok || value == "" {
		return []Finding{{Start: 0, End: 0, Message: "missing Category"}}
	}
	end := start + len(value)
	if strings.Contains(value, ",") {
		return []Finding{{Start: start, End: end, Message: "one category per post: Pelican reads " +
			fmt.Sprintf("%q as a single category; move the rest to Tags", value)}}
	}
	if len(allowed) == 0 {
		return nil
	}
	for _, c := range allowed {
		if value == c {
			return nil
		}
		if strings.EqualFold(value, c) {
			return []Finding{{Start: start, End: end, Message: fmt.Sprintf("category is %q", c)}}
		}
	}
	return []Finding{{Start: start, End: end,
		Message: fmt.Sprintf("unknown category %q: use one of %s", value, strings.Join(allowed, ", "))}}
}

var tagShape = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func checkTags(src string, allowed []string) []Finding {
	if header(src) == "" {
		return nil
	}
	value, start, ok := field(src, "Tags")
	if !ok {
		return nil
	}
	known := map[string]bool{}
	byKey := map[string]string{} // normalised form -> allowed tag
	for _, t := range allowed {
		known[t] = true
		byKey[tagKey(t)] = t
	}
	var out []Finding
	seen := map[string]bool{}
	off := 0
	for _, part := range strings.Split(value, ",") {
		tag := strings.TrimSpace(part)
		s := start + off + strings.Index(part, tag)
		off += len(part) + 1
		if tag == "" {
			continue
		}
		f := Finding{Start: s, End: s + len(tag)}
		key := tagKey(tag)
		switch {
		case seen[key]:
			f.Message = fmt.Sprintf("duplicate tag %q", tag)
		case known[tag]:
			seen[key] = true
			continue
		case byKey[key] != "":
			f.Message = fmt.Sprintf("tag is %q", byKey[key])
		case !tagShape.MatchString(tag):
			f.Message = fmt.Sprintf("tags are lowercase and hyphenated: %q", suggestTag(tag))
		case len(allowed) > 0:
			f.Message = fmt.Sprintf("unknown tag %q: pick an existing tag or add it to %s", tag, ConfigFile)
		default:
			seen[key] = true
			continue
		}
		seen[key] = true
		out = append(out, f)
	}
	return out
}

// tagKey normalises a tag so variants compare equal: case, hyphens,
// underscores, spaces and a plural "s" are ignored.
func tagKey(t string) string {
	k := strings.ToLower(strings.NewReplacer("-", "", "_", "", " ", "").Replace(t))
	if len(k) > 3 && strings.HasSuffix(k, "s") && !strings.HasSuffix(k, "ss") {
		k = k[:len(k)-1]
	}
	return k
}

var camelBreak = regexp.MustCompile(`([a-z0-9])([A-Z])`)

func suggestTag(t string) string {
	t = camelBreak.ReplaceAllString(t, "$1-$2")
	t = strings.ToLower(strings.NewReplacer("_", "-", " ", "-").Replace(t))
	return t
}
