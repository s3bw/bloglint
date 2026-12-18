package lint

import (
	"fmt"
	"strings"
	"testing"
)

// Each case is a snippet of prose and the rules expected to fire, in order.
// Many come from real posts, including ones that used to be false positives.
var cases = []struct {
	text string
	want []string
}{
	// comma-splice
	{"store the result in a map, however this isn't the final board.", []string{"comma-splice"}},
	{"in a map, however\nthis isn't the final board.", []string{"comma-splice"}},
	{"There are, however, a few ways to do this.", nil},
	{"the system agrees on the order, otherwise you might compute different balances.", []string{"comma-splice"}},

	// its
	{"Nintendo got it's start selling playing cards.", []string{"its"}},
	{"a system with it's\nown trade-offs", []string{"its"}},
	{"its a good idea", []string{"its"}},
	{"it finds expressions who's outcome is constant", []string{"its"}},
	{"It's best to wait. The library has its own loop.", nil},

	// intro-comma
	{"However if you nail a peg", []string{"intro-comma"}},
	{"For example we may wish to protect it.", []string{"intro-comma"}},
	{"However, if you nail a peg", nil},
	{"However hard you try", nil},
	{"Instead of waiting", nil},

	// semicolon
	{"Finally; we ship it.", []string{"semicolon"}},
	{"The truth is; nobody reads it.", []string{"semicolon"}},
	{"There are three steps;\n\n- one\n- two", []string{"semicolon"}},
	{"It works; the tests pass.", nil},

	// hyphen-compound
	{"we start with the high level\ndesign", []string{"hyphen-compound"}},
	{"face a take home project", []string{"hyphen-compound"}},
	{"in the long term we win", nil},
	{"keep it up to date with main", nil},
	{"a high-level design", nil},

	// split-word
	{"fairly straight forward", []string{"split-word"}},
	{"It happened over night.", []string{"split-word"}},
	{"we did it in-order-to win", []string{"split-word"}},

	// verb-compound
	{"we need to setup a user object", []string{"verb-compound"}},
	{"they should setup\nstructures", []string{"verb-compound"}},
	{"go to setup page", nil},
	{"the setup was quick", nil},

	// agreement
	{"There's two ways we can shift bits.", []string{"agreement"}},
	{"there's some truth to it", nil},

	// apostrophe
	{"no one want's to take the risk", []string{"apostrophe"}},
	{"this let's you fight inflation", []string{"apostrophe"}},
	{"Let's go.", nil},

	// possessive
	{"it hampers the teams ability to develop", []string{"possessive"}},

	// then-than, advice
	{"this is better then that", []string{"then-than"}},
	{"take their advise seriously", []string{"advice"}},
	{"We would advice against it", []string{"advice"}},
	{"We would advise against it", nil},

	// spelling
	{"Recieve the habbit", []string{"spelling", "spelling"}},

	// proper-noun
	{"We wrote it in python and pushed to Github.", []string{"proper-noun", "proper-noun"}},
	{"Run it with docker-compose.", nil},
	{"See python.org for details.", nil},
	{"pro-ai agitprop", []string{"proper-noun"}},

	// british
	{"we must organize the modeling work", []string{"british", "british"}},
	{"optimization of colorless gas", []string{"british", "british"}},
	{"resize the window and win a prize", nil},
	{"> Organizations which design systems\n", nil},
	{`the "Love of Labor Grant"`, nil},

	// repeated-word
	{"it's good be be familiar", []string{"repeated-word"}},
	{"one where\nwhere the attacker", []string{"repeated-word"}},
	{"We know that that is true.", nil},
	{"The end\n\nThe next paragraph", nil},

	// that-who
	{"Engineers that avoid failure don't learn.", []string{"that-who"}},
	{"aware of colleagues\nthat are feeling stretched", []string{"that-who"}},
	{"It reminds software engineers that we have them.", nil},
	{"the one that suited me", nil},
	{"teams that ship often", nil},
	{"> the developer that wrote this\n", nil},

	// closed-compound
	{"As the code base grows", []string{"closed-compound"}},
	{"with team mates of varying experience", []string{"closed-compound"}},

	// phrasal-hyphen
	{"Loan sharks come-up with guesses", []string{"phrasal-hyphen"}},
	{"we need to set-up the server", []string{"phrasal-hyphen"}},
	{"a follow-up meeting", nil},
	{"a start-up company", nil},

	// semicolon, extended
	{"ask questions like; how would you design it", []string{"semicolon"}},

	// heading-level
	{"## Objects\n", []string{"heading-level"}},
	{"### Section\n\n#### Sub-section\n", nil},
	{"#### Sports\n\n### Apple\n", []string{"heading-level"}},
	{"### A\n\n##### Too Deep\n", []string{"heading-level"}},

	// parenthetical
	{"the fix (which took far longer than expected) landed", []string{"parenthetical"}},
	{"the fix (v2) landed", nil},

	// weak-opener and i-first-sentence
	{"So far it works.", []string{"weak-opener"}},
	{"We ship it, so it works.", nil},
	{"I think it works.", []string{"i-first-sentence"}},
	{"Tests pass. I think it works.", nil},
	{"Title: X\nSummary: I built a thing.\n\nIt works.", []string{"i-first-sentence"}},
	{"Title: X\nSummary: It works.\n\nI built a thing.", []string{"i-first-sentence"}},

	// comma-splice, "instead" before a new subject
	{"components that never fail, instead we should\nthink about it", []string{"comma-splice"}},
	{"We chose Go, instead of Rust.", nil},
	{"We could, instead, wait.", nil},

	// its, after a preposition
	{"Redundancy at it's finest.", []string{"its"}},
	{"a neat method for it's strings", []string{"its"}},
	{"Nintendo, from it's start", []string{"its"}}, // once, not twice
	{"To me, it's fine. It's finest when fresh.", nil},
	{"the page we sent you to it's not there", nil},

	// agreement, singular after a plural determiner
	{"a line of defence against those unforeseen\nsituation.", []string{"agreement"}},
	{"solving these type of questions", []string{"agreement"}},
	{"these number are too hot", []string{"agreement"}},
	{"those unforeseen situations", nil},
	{"those problem areas and these system calls", nil},
	{"these result in a crash", nil},
	{"these make the case for it", nil},
	{"many a situation", nil},

	// agreement, verb separated from its subject
	{"in an\naccident the manual override of their electronic doors were\nhidden", []string{"agreement"}},
	{"the manual override of their electronic doors was hidden", nil},
	{"a number of users are waiting", nil},
	{"the latest cohort of uni students are winning", nil},
	{"the doors at the back of the buses are shut", nil},
	{"the start and the end of the loops are marked", nil},
	{"a discussion of CAP since databases have moved on", nil},

	// time-possessive
	{"an\nhours drive from the rental company", []string{"time-possessive"}},
	{"give two weeks notice", []string{"time-possessive"}},
	{"an hour's drive, or two hours' walk", nil},
	{"two hours later, after three days of rain", nil},

	// redundant-unit
	{"that last 20%\npercent is harder", []string{"redundant-unit"}},
	{"it cost $2.7 billion dollars", []string{"redundant-unit"}},
	{"the last 20% is harder, and cost $5", nil},

	// idiom
	{"Tesla came under heat in 2025", []string{"idiom"}},
	{"Tesla came under fire; metal expands under heat.", nil},

	// proper-noun, only where "twitch" is the site
	{"A twitch streamer was on a podcast", []string{"proper-noun"}},
	{"It made my eye twitch.", nil},

	// directives that Pelican strips
	{"[//]: # (bloglint-disable-next-line its)\nNintendo got it's start.", nil},
	{"[//]: # (bloglint-disable-file)\n\nNintendo got it's start.", nil},
	{"[//]: # (bloglint-disable-next-paragraph its)\n\nOne line.\nNintendo got it's start.\n\nIt's own way.", []string{"its"}},

	// summary-footnote
	{"Title: X\nSummary: Fast,[^1] and cheap.\n\nBody.", []string{"summary-footnote"}},
	{"Title: X\nSummary: It handles 10k\n    requests per second.[^1] This\n\nBody.", []string{"summary-footnote"}},
	{"Title: X\nSummary: Fast and cheap.\n\nBody with a note.[^1]\n\n[^1]: The note.", nil},

	// bare-url
	{"See https://btree.app/ for a demo.", []string{"bare-url"}},
	{"Read it here: https://example.com/a.", []string{"bare-url"}},
	{"See <https://btree.app/> or [btree](https://btree.app/).", nil},
	{"[ref]: https://example.com/x", nil},
	{"`curl https://example.com`", nil},
	{"```\ncurl https://example.com\n```\n", nil},
	{"<iframe src=\"https://example.com\"></iframe>", nil},

	// masking
	{"Use `it's own` in code.", nil},
	{"```\nits a python thing\n```\n", nil},
	{"Para.\n\n    its a code block\n", nil},
	{"- item\n\n    its a list paragraph\n", []string{"its"}},
	{"[a link](https://github.com/python/its-a-thing)", nil},
	{"<span class=\"python\">x</span>", nil},
	{"Title: Leading Fitness\nDate: 2026-12-16\nTags: python, github\nSummary: Fitness\n    over time.\n\nFitness is good.", nil},
	{"Title: Hello\nSummary: We use python.\n\nBody.", []string{"proper-noun"}},

	// directives
	{"<!-- bloglint-disable-next-line its -->\nNintendo got it's start.", nil},
	{"Nintendo got it's start. <!-- bloglint-disable-line -->", nil},
	{"<!-- bloglint-disable-file its -->\n\nNintendo got it's start.", nil},
	{"<!-- bloglint-disable-next-line spelling -->\nNintendo got it's start.", []string{"its"}},
}

func TestRules(t *testing.T) {
	var rules []Rule
	for _, r := range Rules {
		if r.Tier == Core {
			rules = append(rules, r)
		}
	}
	for _, c := range cases {
		var got []string
		for _, d := range Lint(c.text, rules) {
			got = append(got, d.Rule)
		}
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%q\n  got  %v\n  want %v", c.text, got, c.want)
		}
	}
}

var styleCases = []struct {
	text string
	want []string
}{
	{"### Setting up the board\n", []string{"heading-case"}},
	{"### Long-term risks\n", []string{"heading-case"}},
	{"### Setting Up the Board\n", nil},
	{"### Is It a Star Sign or an LLM?\n", nil},
	{"### Localisation Built-In\n", nil},
	{"### Localisation built-in\n", []string{"heading-case"}},
	{"### Using macOS and gRPC\n", nil},
	{"### Dict.setdefault\n", nil},
	{"I learned it the hard way.", []string{"learnt"}},
	{"a case of learned helplessness", nil},
	{"tickets, souvenirs, and entrance fees", []string{"oxford-comma"}},
	{"tickets, souvenirs and entrance fees", nil},
	{"it fails, we retry, and then give up", nil},
}

func TestStyleRules(t *testing.T) {
	var style []Rule
	for _, r := range Rules {
		if r.Tier == Style {
			style = append(style, r)
		}
	}
	for _, c := range styleCases {
		var got []string
		for _, d := range Lint(c.text, style) {
			got = append(got, d.Rule)
		}
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%q\n  got  %v\n  want %v", c.text, got, c.want)
		}
	}
}

var habitCases = []struct {
	text string
	want []string
}{
	{"Tests pass. I think it works.", []string{"i-opener"}},
	{"I think it works. Tests pass.", nil}, // i-first-sentence covers it
	{"It works. I've checked.", []string{"i-opener"}},
	{"Do I think so?", nil},
	{"It's just a test.", []string{"filler"}},
	{"Even though it works, we wait.", nil},
	{"the result - and the cost", []string{"dash-aside"}},
	{"- a list item", nil},
	{"a well-known name", nil},
	{strings.Repeat("word ", 36) + "end.", []string{"long-sentence"}},
	{strings.Repeat("word ", 30) + "end.", nil},
}

func TestHabitRules(t *testing.T) {
	var habits []Rule
	for _, r := range Rules {
		if r.Tier == Habits {
			habits = append(habits, r)
		}
	}
	for _, c := range habitCases {
		var got []string
		for _, d := range Lint(c.text, habits) {
			got = append(got, d.Rule)
		}
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%q\n  got  %v\n  want %v", c.text, got, c.want)
		}
	}
}

func TestWeakOpenerSeverity(t *testing.T) {
	src := "Title: X\nSummary: A post.\n\nIntro. So we begin.\n\nLater. So we go on.\n\n### Section\n\nSo we start again.\n"
	var got []string
	for _, d := range Lint(src, Rules) {
		if d.Rule == "weak-opener" {
			got = append(got, fmt.Sprintf("%d:%s", d.Line, d.Severity))
		}
	}
	want := "4:warning,6:info,10:warning"
	if strings.Join(got, ",") != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestPosition(t *testing.T) {
	src := "Title: X\n\nOne line.\nNintendo got it's start."
	ds := Lint(src, Rules)
	if len(ds) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(ds))
	}
	d := ds[0]
	if d.Line != 4 || d.Col != 14 || d.EndLine != 4 || d.EndCol != 18 || d.Text != "it's" {
		t.Errorf("got %+v", d)
	}
}

func TestMaskKeepsLength(t *testing.T) {
	src := "Title: Café\nTags: a\n\n```go\nx := `y`\n```\nSee <b>[it](http://x.y/z)</b> — done.\n"
	m := Mask(src)
	if len(m) != len(src) || strings.Count(m, "\n") != strings.Count(src, "\n") {
		t.Fatalf("mask changed length or lines:\n%q\n%q", src, m)
	}
}
