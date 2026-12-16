package lint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMetadataRules(t *testing.T) {
	cfg := &Config{
		Categories: []string{"Engineering", "AI"},
		Tags:       []string{"teams", "data-structures", "python"},
	}
	cases := []struct {
		header string
		want   []string // messages, in order
	}{
		{"Category: Engineering\nTags: python, teams", nil},
		{"Category: engineering\nTags: python", []string{`category is "Engineering"`}},
		{"Category: Software\nTags: python", []string{`unknown category "Software"`}},
		{"Category: chess, software\nTags: python", []string{"one category per post"}},
		{"Category: AI\nTags: team, datastructures, Python", []string{`tag is "teams"`, `tag is "data-structures"`, `tag is "python"`}},
		{"Category: AI\nTags: DesignPatterns", []string{`lowercase and hyphenated: "design-patterns"`}},
		{"Category: AI\nTags: python, python", []string{`duplicate tag "python"`}},
		{"Category: AI\nTags: nuance", []string{`unknown tag "nuance"`}},
	}
	for _, c := range cases {
		src := "Title: X\n" + c.header + "\nSummary: Y.\n\nBody."
		var got []string
		for _, d := range Lint(src, MetadataRules(cfg)) {
			got = append(got, d.Message)
		}
		if len(got) != len(c.want) {
			t.Errorf("%q\n  got  %q\n  want %q", c.header, got, c.want)
			continue
		}
		for i := range got {
			if !strings.Contains(got[i], c.want[i]) {
				t.Errorf("%q\n  got  %q\n  want %q", c.header, got[i], c.want[i])
			}
		}
	}
}

func TestMetadataRulesWithoutConfig(t *testing.T) {
	src := "Title: X\nCategory: anything\nTags: whatever, DesignPatterns\n\nBody."
	ds := Lint(src, MetadataRules(nil))
	if len(ds) != 1 || ds[0].Rule != "tags" {
		t.Errorf("without a config only shape checks should run, got %+v", ds)
	}
}

func TestTagPosition(t *testing.T) {
	src := "Title: X\nCategory: AI\nTags: python,  team\n\nBody."
	ds := Lint(src, MetadataRules(&Config{Categories: []string{"AI"}, Tags: []string{"python", "teams"}}))
	if len(ds) != 1 || ds[0].Line != 3 || ds[0].Col != 16 || ds[0].Text != "team" {
		t.Errorf("got %+v", ds)
	}
}

func TestFindConfig(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "content", "drafts")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ConfigFile), []byte(`{"categories": ["AI"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, path, err := FindConfig(sub)
	if err != nil || cfg == nil || cfg.Categories[0] != "AI" || path != filepath.Join(root, ConfigFile) {
		t.Errorf("got %+v %q %v", cfg, path, err)
	}
}
