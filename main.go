// Command bloglint checks Markdown blog posts for recurring grammar,
// spelling and style mistakes.
//
//	bloglint [flags] [file|dir|-]...
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/s3bw/bloglint/lint"
)

func main() {
	os.Exit(run())
}

func run() int {
	format := flag.String("format", "text", "output format: text or json")
	stats := flag.Bool("stats", false, "print a count of findings per rule")
	style := flag.Bool("style", false, "also run house-style rules (see -list-rules)")
	habits := flag.Bool("habits", false, "run the editing-habit rules on every file, not just drafts under an inprogress/ directory")
	disable := flag.String("disable", "", "comma-separated rules to skip")
	only := flag.String("only", "", "comma-separated rules to run")
	listRules := flag.Bool("list-rules", false, "list the rules and exit")
	stdinName := flag.String("stdin-filename", "<stdin>", "file name to report when reading from stdin")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: bloglint [flags] [file|dir|-]...\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *listRules {
		for _, r := range allRules(nil) {
			tier := ""
			if r.Tier != lint.Core {
				tier = " (" + string(r.Tier) + ")"
			}
			fmt.Printf("%-16s %-8s %s%s\n", r.ID, r.Severity, r.Description, tier)
		}
		return 0
	}

	// Rules depend on the file: editing-habit rules run on drafts under an
	// inprogress/ directory (or everywhere with -habits), and the category
	// and tag rules use the nearest bloglint.json.
	if _, err := selectRules(allRules(nil), *only, *disable, nil); err != nil {
		fmt.Fprintln(os.Stderr, "bloglint:", err)
		return 2
	}
	configs := map[string]*lint.Config{}
	rulesFor := func(name string) ([]lint.Rule, error) {
		dir := filepath.Dir(name)
		cfg, ok := configs[dir]
		if !ok {
			var err error
			if cfg, _, err = lint.FindConfig(dir); err != nil {
				return nil, err
			}
			configs[dir] = cfg
		}
		tiers := map[lint.Tier]bool{lint.Core: true, lint.Style: *style, lint.Habits: *habits || isDraft(name)}
		return selectRules(allRules(cfg), *only, *disable, tiers)
	}

	args := flag.Args()
	if len(args) == 0 {
		args = []string{"-"}
	}
	files, err := expand(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bloglint:", err)
		return 2
	}

	type result struct {
		File string `json:"file"`
		lint.Diagnostic
	}
	var results []result
	for _, f := range files {
		var src []byte
		name := f
		if f == "-" {
			name = *stdinName
			src, err = io.ReadAll(os.Stdin)
		} else {
			src, err = os.ReadFile(f)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "bloglint:", err)
			return 2
		}
		rules, err := rulesFor(name)
		if err != nil {
			fmt.Fprintln(os.Stderr, "bloglint:", err)
			return 2
		}
		for _, d := range lint.Lint(string(src), rules) {
			results = append(results, result{name, d})
		}
	}

	switch {
	case *stats:
		counts := map[string]int{}
		for _, r := range results {
			counts[r.Rule]++
		}
		ids := make([]string, 0, len(counts))
		for id := range counts {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return counts[ids[i]] > counts[ids[j]] })
		for _, id := range ids {
			fmt.Printf("%5d  %s\n", counts[id], id)
		}
		fmt.Printf("%5d  total in %d files\n", len(results), len(files))
	case *format == "json":
		if results == nil {
			results = []result{}
		}
		if err := json.NewEncoder(os.Stdout).Encode(results); err != nil {
			fmt.Fprintln(os.Stderr, "bloglint:", err)
			return 2
		}
	default:
		for _, r := range results {
			fmt.Printf("%s:%s  (%s)\n", r.File, r.Diagnostic, r.Text)
		}
	}

	if len(results) > 0 {
		return 1
	}
	return 0
}

// selectRules picks the rules to run. Opt-in tiers run when switched on, and
// any rule runs when named in -only.
// isDraft reports whether a file is a draft, i.e. under an inprogress/
// directory.
func isDraft(name string) bool {
	abs, err := filepath.Abs(name)
	if err != nil {
		abs = name
	}
	for _, part := range strings.Split(filepath.ToSlash(abs), "/") {
		if part == "inprogress" {
			return true
		}
	}
	return false
}

func allRules(cfg *lint.Config) []lint.Rule {
	return append(append([]lint.Rule{}, lint.Rules...), lint.MetadataRules(cfg)...)
}

func selectRules(all []lint.Rule, only, disable string, tiers map[lint.Tier]bool) ([]lint.Rule, error) {
	known := map[string]bool{}
	for _, r := range all {
		known[r.ID] = true
	}
	parse := func(s string) (map[string]bool, error) {
		m := map[string]bool{}
		for _, id := range strings.Split(s, ",") {
			if id = strings.TrimSpace(id); id == "" {
				continue
			}
			if !known[id] {
				return nil, fmt.Errorf("unknown rule %q (see -list-rules)", id)
			}
			m[id] = true
		}
		return m, nil
	}
	on, err := parse(only)
	if err != nil {
		return nil, err
	}
	off, err := parse(disable)
	if err != nil {
		return nil, err
	}
	var rules []lint.Rule
	for _, r := range all {
		wanted := on[r.ID] || len(on) == 0 && tiers[r.Tier]
		if wanted && !off[r.ID] {
			rules = append(rules, r)
		}
	}
	return rules, nil
}

// expand replaces directories with the Markdown files beneath them.
func expand(args []string) ([]string, error) {
	var files []string
	for _, a := range args {
		info, err := os.Stat(a)
		if a == "-" || err == nil && !info.IsDir() {
			files = append(files, a)
			continue
		}
		if err != nil {
			return nil, err
		}
		err = filepath.WalkDir(a, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(p, ".md") {
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}
