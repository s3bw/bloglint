package lint

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Rules is the default rule set, roughly ordered by how often each mistake
// turns up in the blog.
var Rules = []Rule{
	{
		ID: "comma-splice", Severity: Warning,
		Description: `", however" or ", instead we" joining two sentences`,
		Check: all(
			find(`(, (however|therefore|consequently|moreover|furthermore|nevertheless|nonetheless|otherwise))\b[^,.;:]`, 1, spliceMsg),
			// "instead" also ends a clause, so only before a new subject.
			find(`(, (instead)) (?:we|you|i|I|they|he|she|it|there|this|these)\b`, 1, spliceMsg),
		),
	},
	{
		ID: "its", Severity: Error,
		Description: "it's/its and who's/whose",
		Check: all(
			find(`(?i)\b(it's) (`+strings.Join(itsNouns, "|")+`)\b`, 1,
				msg(`possessive is "its"`)),
			// After a preposition "it's" is nearly always possessive: "at it's finest".
			find(`(?i)\b(?:at|of|with|to|from|for|by|in|on|into|within|through) (it's) ([a-z]+)\b`, 1,
				func(m []string) string {
					next := strings.ToLower(m[2])
					if itsVerbNext[next] || itsPossessed[next] {
						return "" // "the page I sent you to it's not", or reported above
					}
					return `possessive is "its"`
				}),
			find(`(?i)\b(its) (a|an|the|not|been|going|got|just|very|so|too|also|still|because|why|what|how|never|always|really|my|your|our|their)\b`, 1,
				msg(`"it's" (it is) or "its" (belonging to it)?`)),
			find(`(?i)\b(who's) (outcome|job|responsibility|turn|fault|idea|role|name|team|work|code|opinion|decision|problem)\b`, 1,
				msg(`possessive is "whose"`)),
		),
	},
	{
		ID: "intro-comma", Severity: Warning,
		Description: "missing comma after an introductory word or phrase",
		Check: find(`\b(However|Therefore|Consequently|Nevertheless|Nonetheless|Furthermore|Moreover|Additionally|Alternatively|Similarly|Otherwise|Meanwhile|Instead|For example|For instance|In other words|On the other hand|As a result|In addition|In practice|In short|In fact|Of course|That said) ([a-zA-Z]+)`, 1,
			func(m []string) string {
				next := strings.ToLower(m[2])
				if m[1] == "However" && howeverDegree[next] || m[1] == "Instead" && next == "of" {
					return ""
				}
				return fmt.Sprintf(`add a comma after "%s"`, m[1])
			}),
	},
	{
		ID: "semicolon", Severity: Warning,
		Description: "semicolon used as a pause instead of a comma or colon",
		Check: all(
			find(`\b(Finally|However|Namely|Alternatively|Additionally|Furthermore|Moreover|Therefore|Also|Firstly|Secondly|Thirdly|Lastly|First|Second|Third|Instead|Similarly|Otherwise|Meanwhile|Again|Basically|Essentially|Ultimately|Overall|Unfortunately|Interestingly|Thus|Hence)\s*(;)`, 2,
				func(m []string) string { return fmt.Sprintf(`use a comma after "%s"`, m[1]) }),
			find(`(?i)\b(include|includes|including|following|follows|as follows|below|like|such as|for example|e\.g\.|the (?:truth|thing|reason|problem|point|question|answer|idea|result|catch) is)\s*(;)`, 2,
				msg(`use a colon to introduce what follows`)),
			find(`(;)[ \t]*\n(?:[ \t]*\n)?[ \t]*(?:[-*+]|\d+\.)[ \t]`, 1,
				msg(`use a colon before a list`)),
		),
	},
	{
		ID: "hyphen-compound", Severity: Warning,
		Description: "compound modifier missing its hyphen",
		Check: find(`(?i)(?:\b([a-z]+) )?\b(high level|low level|long term|short term|take home|self help|low performing|high performing|high quality|low quality|high impact|low impact|real time|open source|third party|end to end|well known|well defined|well written|up to date|out of date|day to day|one off|first class|last minute|fast paced|data driven|test driven|long running|long lived|short lived|hard coded|user facing|client side|server side|cross functional|decision making|problem solving) ([a-z]+)\b`, 2,
			func(m []string) string {
				prev, phrase, next := strings.ToLower(m[1]), strings.ToLower(m[2]), strings.ToLower(m[3])
				if notModified[next] || (prev == "the" || prev == "in") && predicateAfterThe[phrase] {
					return ""
				}
				return fmt.Sprintf(`hyphenate the compound modifier: "%s"`, strings.ReplaceAll(phrase, " ", "-"))
			}),
	},
	{
		ID: "that-who", Severity: Warning, SkipQuotes: true,
		Description: `"that" referring to people ("engineers that" → "engineers who")`,
		Check: find(`(?i)(?:\b([a-z]+) )?(?:\b([a-z]+) )?\b(people|person|someone|somebody|anyone|anybody|everyone|everybody|nobody|no one|engineers?|developers?|programmers?|managers?|leaders?|users?|candidates?|members?|employees?|colleagues?|customers?|clients?|founders?|investors?|interviewers?|students?|readers?|players?|individuals?|humans?|men|women|children|friends?|those) (that)\b`, 4,
			func(m []string) string {
				if tellVerbs[strings.ToLower(m[1])] || tellVerbs[strings.ToLower(m[2])] {
					return "" // "convince (software) engineers that testing matters"
				}
				return fmt.Sprintf(`for people, use "who": "%s who"`, m[3])
			}),
	},
	{
		ID: "closed-compound", Severity: Warning,
		Description: `compounds written as one word ("code base" → "codebase")`,
		Check: substitute(map[string]string{
			"code base": "codebase", "code-base": "codebase", "code bases": "codebases",
			"team mate": "teammate", "team-mate": "teammate", "team mates": "teammates", "team-mates": "teammates",
			"work flow": "workflow", "work flows": "workflows", "time line": "timeline", "time lines": "timelines",
			"screen shot": "screenshot", "screen shots": "screenshots", "key word": "keyword", "key words": "keywords",
			"book shelf": "bookshelf", "home page": "homepage", "file name": "filename", "file names": "filenames",
		}, false, func(orig, repl string) string { return fmt.Sprintf(`write "%s"`, repl) }),
	},
	{
		ID: "phrasal-hyphen", Severity: Warning,
		Description: `hyphenated phrasal verbs ("come-up with" → "come up with")`,
		Check: all(
			// Never nouns, so always wrong.
			find(`(?i)\b((?:come|came|coming|figure|figured|figuring|find|found|finding|carry|carried|carrying|wrap|wrapped|wrapping|end|ended|ending|turn|turned|turning|give|gave|giving)-(?:up|out|in|off|down|over|through|back))\b`, 1,
				func(m []string) string {
					return fmt.Sprintf(`no hyphen in the verb: "%s"`, strings.Replace(m[1], "-", " ", 1))
				}),
			// Nouns when hyphenated ("a follow-up"), so only after a verb cue.
			find(`(?i)\b(?:to|will|can|could|should|would|must|might|may|don't|didn't|doesn't|won't|can't|cannot|let's|please|we|i|you|they|[a-z]+'ll) ((?:set|check|log|sign|follow|break|work|pick|roll|clean|show|back|look|hand|kick|write|drop|start|tear)-(?:up|out|in|off|down|over|through|back))\b`, 1,
				func(m []string) string {
					return fmt.Sprintf(`as a verb, no hyphen: "%s"`, strings.Replace(m[1], "-", " ", 1))
				}),
		),
	},
	{
		ID: "heading-level", Severity: Warning,
		Description: "subheadings are ### (#### only nested under ###)",
		Check:       headingLevel,
	},
	{
		ID: "parenthetical", Severity: Warning, SkipQuotes: true,
		Description: "long parenthetical asides",
		Check: find(`(\([a-z][^()\n]{20,}\))`, 1,
			msg(`parenthetical aside: move it to a footnote ([^1])`)),
	},
	{
		ID: "weak-opener", Severity: Info,
		Description: `sentences opening with "So", "But", "Also", "Now"... (warning in a section's first paragraph)`,
		Check:       weakOpeners,
	},
	{
		ID: "i-first-sentence", Severity: Error,
		Description: `a post (or its Summary) starting with "I"`,
		Check: func(text string) []Finding {
			return openers(text, iOpener, func(o opener) string {
				if !o.firstSentence {
					return ""
				}
				return `don't open a post with "I": lead with the idea`
			})
		},
	},
	{
		ID: "summary-footnote", Severity: Error, Raw: true,
		Description: "footnote references in the Summary, which has no footnotes to point to",
		Check: func(src string) []Finding {
			start, end, ok := summarySpan(src)
			if !ok {
				return nil
			}
			var out []Finding
			for _, loc := range footnoteRef.FindAllStringIndex(src[start:end], -1) {
				out = append(out, Finding{Start: start + loc[0], End: start + loc[1],
					Message: "footnote in the Summary: it shows on index pages and link previews without its note, so drop it"})
			}
			return out
		},
	},
	{
		ID: "bare-url", Severity: Warning, Raw: true,
		Description: "bare URLs, which Markdown doesn't make clickable",
		Check: func(src string) []Finding {
			var out []Finding
			for _, loc := range bareURL.FindAllStringIndex(maskKeepingURLs(src), -1) {
				end := loc[1]
				for end > loc[0] && strings.ContainsRune(".,;:!?'\"", rune(src[end-1])) {
					end-- // trailing punctuation belongs to the sentence
				}
				out = append(out, Finding{Start: loc[0], End: end,
					Message: fmt.Sprintf("bare URL isn't clickable: write <%s> or [text](%s)", src[loc[0]:end], src[loc[0]:end])})
			}
			return out
		},
	},
	{
		ID: "split-word", Severity: Error,
		Description: "single words wrongly split or hyphenated",
		Check: substitute(map[string]string{
			"in-order-to": "in order to", "with-in": "within", "hind-sight": "hindsight", "hind sight": "hindsight",
			"through-out": "throughout", "through out": "throughout", "straight forward": "straightforward",
			"straight-forward": "straightforward", "on going": "ongoing", "on-going": "ongoing", "over night": "overnight",
			"now-a-days": "nowadays", "now a days": "nowadays", "nowdays": "nowadays", "what ever": "whatever",
			"no-where": "nowhere", "no where": "nowhere", "co-ordinates": "coordinates", "co-ordinate": "coordinate",
			"any where": "anywhere", "some where": "somewhere", "every where": "everywhere", "there fore": "therefore",
			"never the less": "nevertheless", "can not": "cannot", "web site": "website", "alot": "a lot",
			"noone": "no one", "infact": "in fact", "aswell": "as well", "incase": "in case", "eachother": "each other",
			"atleast": "at least", "everytime": "every time",
		}, false, func(orig, repl string) string { return fmt.Sprintf(`write "%s"`, repl) }),
	},
	{
		ID: "verb-compound", Severity: Warning,
		Description: `noun form used as a verb ("to setup" → "to set up")`,
		Check: find(`(?i)\b(to|will|can|could|should|would|must|might|may|don't|didn't|doesn't|won't|can't|cannot|let's|please|have|has|had|been|be|being|[a-z]+'ve|[a-z]+'ll|we|i|you|they) (setup|workout|layout|pickup|login|logout|signup|backup|lookup|checkout|rollout|shutdown|breakdown|cleanup|followup|handoff|buildup|teardown|rollback|kickoff|writeup|walkthrough|dropoff|startup)(?: ([a-z]+))?\b`, 2,
			func(m []string) string {
				if nounAfterCompound[strings.ToLower(m[3])] {
					return ""
				}
				return fmt.Sprintf(`as a verb, write "%s"`, verbCompounds[strings.ToLower(m[2])])
			}),
	},
	{
		ID: "agreement", Severity: Warning,
		Description: `agreement ("there's two ways", "those situation", "the state of the tests are")`,
		Check: all(find(`(?i)\b(there's|there is|here's|here is|there was|where's) (two|three|four|five|six|seven|eight|nine|ten|several|many|multiple|numerous|a few|a couple|a number|lots|plenty|loads|tons|few|\d+)\b`, 1,
			func(m []string) string {
				l := strings.ToLower(m[1])
				fix := strings.Replace(strings.Replace(strings.Replace(l, "'s", " are", 1), " is", " are", 1), " was", " were", 1)
				return fmt.Sprintf(`plural subject: "%s"`, fix)
			}),
			pluralDeterminer,
			distantSubject,
		),
	},
	{
		ID: "apostrophe", Severity: Error,
		Description: `apostrophes in verbs ("want's", "let's you")`,
		Check: all(
			find(`(?i)\b((?:want|need|seem|make|take|give|think|know|mean|get)'s)\b`, 1,
				func(m []string) string {
					return fmt.Sprintf(`verb, not possessive: "%s"`, strings.Replace(m[1], "'", "", 1))
				}),
			find(`(?i)\b(let's) (you|us|them|him|her|it|the|people|users?|developers?|engineers?|teams?|me|someone|anyone|everyone|readers?|candidates?|customers?|clients?)\b`, 1,
				msg(`"lets" (allows); "let's" means "let us"`)),
		),
	},
	{
		ID: "possessive", Severity: Hint,
		Description: `possible missing possessive apostrophe ("teams ability")`,
		Check: find(`\b(teams|users|candidates|customers|clients|engineers|developers|managers|companies|employees|readers|players|students) (ability|abilities|hands|reaction|reactions|perspective|attention|expectations|morale|productivity|interests|responsibility|capacity|confidence|wellbeing|motivation|ownership|autonomy)\b`, 1,
			func(m []string) string {
				return fmt.Sprintf(`possessive? "%s's" or "%s'"`, strings.TrimSuffix(m[1], "s"), m[1])
			}),
	},
	{
		ID: "time-possessive", Severity: Error,
		Description: `missing apostrophe in a length of time ("an hours drive")`,
		Check: all(
			find(`(?i)\b(?:a|an|one) ((second|minute|hour|day|week|month|year|decade)s) [a-z]+`, 1,
				func(m []string) string { return fmt.Sprintf(`possessive: "%s's"`, m[2]) }),
			find(`(?i)\b(?:two|three|four|five|six|seven|eight|nine|ten|few|several|many|\d+) ((?:second|minute|hour|day|week|month|year|decade)s) (?:drive|walk|ride|flight|journey|notice|worth|time)\b`, 1,
				func(m []string) string { return fmt.Sprintf(`possessive: "%s'"`, m[1]) }),
		),
	},
	{
		ID: "redundant-unit", Severity: Error,
		Description: `a unit given twice ("20% percent", "$5 dollars")`,
		Check: all(
			find(`(?i)\d(\s?%\s?(?:percent|per cent))\b`, 1, msg(`"%" already says "percent"`)),
			find(`(?i)[$£€]\d[\d,.]*(?: (?:thousand|million|billion|trillion)|k|m|bn)? (dollars|pounds|euros)\b`, 1,
				func(m []string) string { return fmt.Sprintf(`the currency sign already says "%s"`, m[1]) }),
		),
	},
	{
		ID: "idiom", Severity: Error,
		Description: `misremembered set phrases ("came under heat")`,
		Check: all(
			find(`(?i)\b(?:come|comes|came|coming) (under heat)\b`, 1, msg(`the idiom is "under fire" (or "took heat")`)),
			substitute(map[string]string{
				"for all intensive purposes": "for all intents and purposes", "case and point": "case in point",
				"one in the same": "one and the same", "peaked my interest": "piqued my interest",
			}, false, func(orig, repl string) string { return fmt.Sprintf(`the idiom is "%s"`, repl) }),
		),
	},
	{
		ID: "then-than", Severity: Error,
		Description: `"then" used for comparison`,
		Check: find(`(?i)\b(?:more|less|better|worse|rather|other|greater|fewer|larger|smaller|faster|slower|easier|harder|bigger|longer|shorter|higher|lower|cheaper) (then)\b`, 1,
			msg(`comparison uses "than"`)),
	},
	{
		ID: "advice", Severity: Error,
		Description: "advice (noun) vs advise (verb)",
		Check: all(
			find(`(?i)\b(?:some|good|bad|great|sound|the|my|your|his|her|our|their|of|this|that|career|general|any|useful|practical|expert|best|helpful|following|for) (advise)\b`, 1,
				msg(`the noun is "advice"`)),
			find(`(?i)\b(?:i|we|you|they|to|would|could|should|strongly|i'd|we'd) (advice)\b`, 1,
				msg(`the verb is "advise"`)),
		),
	},
	{
		ID: "spelling", Severity: Error,
		Description: "common misspellings",
		Check: substitute(map[string]string{
			"recieve": "receive", "recieved": "received", "recieving": "receiving", "alergic": "allergic",
			"habbit": "habit", "habbits": "habits", "tricker": "trickier", "dependant": "dependent",
			"seperate": "separate", "seperately": "separately", "definately": "definitely", "occured": "occurred",
			"occurence": "occurrence", "untill": "until", "accross": "across", "wierd": "weird", "begining": "beginning",
			"beleive": "believe", "existance": "existence", "persistant": "persistent", "independant": "independent",
			"enviroment": "environment", "goverment": "government", "publically": "publicly", "arguement": "argument",
			"acheive": "achieve", "succesful": "successful", "neccessary": "necessary", "tommorow": "tomorrow",
			"calender": "calendar", "refered": "referred", "liase": "liaise", "millenia": "millennia", "wether": "whether",
			"thankyou": "thank you", "concensus": "consensus", "occassion": "occasion", "embarass": "embarrass",
			"priviledge": "privilege", "maintainance": "maintenance", "truely": "truly", "grammer": "grammar",
		}, false, func(orig, repl string) string { return fmt.Sprintf(`spelling: "%s"`, repl) }),
	},
	{
		ID: "proper-noun", Severity: Warning,
		Description: "capitalisation of product and technology names",
		Check: all(substitute(map[string]string{
			"python": "Python", "postgres": "Postgres", "postgresql": "PostgreSQL", "Postgresql": "PostgreSQL",
			"github": "GitHub", "Github": "GitHub", "gitlab": "GitLab", "Gitlab": "GitLab", "twitter": "Twitter",
			"linkedin": "LinkedIn", "Linkedin": "LinkedIn", "stackoverflow": "Stack Overflow", "Stackoverflow": "Stack Overflow",
			"kubernetes": "Kubernetes", "redis": "Redis", "docker": "Docker", "javascript": "JavaScript",
			"Javascript": "JavaScript", "typescript": "TypeScript", "Typescript": "TypeScript", "golang": "Go",
			"youtube": "YouTube", "Youtube": "YouTube", "instagram": "Instagram", "facebook": "Facebook",
			"google": "Google", "linux": "Linux", "macos": "macOS", "MacOS": "macOS", "Macos": "macOS",
			"chatgpt": "ChatGPT", "Chatgpt": "ChatGPT", "mysql": "MySQL", "Mysql": "MySQL", "ai": "AI",
			"api": "API", "apis": "APIs", "sql": "SQL", "json": "JSON", "yaml": "YAML", "html": "HTML", "css": "CSS",
			"aws": "AWS", "gcp": "GCP", "traefik": "Traefik", "heroku": "Heroku", "reddit": "Reddit", "graphql": "GraphQL", "Graphql": "GraphQL", "nodejs": "Node.js",
		}, true, func(orig, repl string) string { return fmt.Sprintf(`capitalise as "%s"`, repl) }),
			// "twitch" is also an ordinary word, so only where it's the site.
			find(`\b(twitch) (?:streams?|streamers?|streaming|channels?|chat|clips?|viewers?|subs|subscribers?|accounts?)\b`, 1,
				msg(`capitalise as "Twitch"`)),
		),
	},
	{
		ID: "british", Severity: Warning,
		Description: "US spellings in a British-English blog",
		SkipQuotes:  true,
		Check: all(
			substitute(britishWords, false, britishMsg),
			britishIze,
		),
	},
	{
		ID: "repeated-word", Severity: Error,
		Description: `repeated word ("the the")`,
		Check:       repeatedWord,
	},
	{
		ID: "heading-case", Severity: Info, Tier: Style,
		Description: "headings in Title Case",
		Check:       headingCase,
	},
	{
		ID: "learnt", Severity: Info, Tier: Style,
		Description: `"learnt", not "learned"`,
		Check: find(`(?i)\b(learned)(?: ([a-z]+))?\b`, 1,
			func(m []string) string {
				if learnedAdjective[strings.ToLower(m[2])] {
					return "" // "learned helplessness"
				}
				return `house style: "learnt"`
			}),
	},
	{
		ID: "oxford-comma", Severity: Info, Tier: Style,
		Description: "no serial (Oxford) comma",
		Check: find(`(?i)\b[a-z'-]+, [a-z'-]+(,) (and|or) ([a-z'-]+)\b`, 1,
			func(m []string) string {
				if clauseStart[strings.ToLower(m[3])] {
					return "" // "it fails, we retry, and then"
				}
				return fmt.Sprintf(`house style: no comma before "%s" in a list`, m[2])
			}),
	},
	{
		ID: "i-opener", Severity: Hint, Tier: Habits,
		Description: `sentences opening with "I"`,
		Check: func(text string) []Finding {
			return openers(text, iOpener, func(o opener) string {
				if o.firstSentence {
					return "" // i-first-sentence covers it
				}
				return `sentence starts with "I": try leading with the idea`
			})
		},
	},
	{
		ID: "filler", Severity: Hint, Tier: Habits,
		Description: "filler words (also, even, just, really, very...)",
		Check: find(`(?i)\b(also|even|just|really|very|actually|basically|simply|literally|quite)\b(?: ([a-z]+))?`, 1,
			func(m []string) string {
				if strings.EqualFold(m[1], "even") && evenConjunction[strings.ToLower(m[2])] {
					return "" // "even though", "even if"
				}
				return fmt.Sprintf(`filler "%s": does the sentence need it?`, strings.ToLower(m[1]))
			}),
	},
	{
		ID: "dash-aside", Severity: Hint, Tier: Habits,
		Description: `spaced hyphen used as a dash ("this - and that")`,
		Check: find(`[A-Za-z0-9,)'"](\x20[-–]\x20)[A-Za-z(]`, 1,
			msg(`dash aside: use a comma, colon or full stop`)),
	},
	{
		ID: "long-sentence", Severity: Hint, Tier: Habits,
		Description: "sentences over 35 words",
		Check:       longSentences,
	},
}

func spliceMsg(m []string) string {
	return fmt.Sprintf(`comma splice: use a full stop or "; %s,"`, m[2])
}

var (
	// Nouns that make "it's" a possessive whatever comes before it.
	itsNouns = []string{"own", "start", "purpose", "origin", "name", "value", "size", "job", "ability", "owner", "history", "roots", "contents", "behaviour", "behavior", "output", "input", "parent", "children", "users", "inception", "creator", "author", "weight", "shape", "predecessor", "successor", "usage", "lifecycle", "dependencies", "scope"}

	itsPossessed = set(itsNouns...)

	// Words that follow "it is" or "it has", so "it's" may be right.
	itsVerbNext = set("a", "an", "the", "not", "been", "going", "got", "just", "very", "so", "too", "also", "still",
		"because", "why", "what", "how", "where", "when", "never", "always", "really", "my", "your", "our", "their",
		"only", "easy", "hard", "possible", "important", "worth", "like", "about", "clear", "no", "all", "now")

	howeverDegree = set("much", "many", "hard", "long", "far", "often", "good", "bad", "big", "small",
		"large", "little", "few", "strong", "fast", "slow", "well", "high", "low", "great")

	notModified = set("in", "for", "to", "of", "and", "or", "but", "as", "at", "by", "on", "with", "is", "are",
		"was", "were", "it", "we", "i", "you", "they", "this", "that", "the", "a", "an", "than", "so", "then",
		"when", "if", "from", "into", "can", "will", "would", "should", "has", "have", "had", "be", "because",
		"while", "until", "where", "which", "who", "about", "over", "under", "after", "before", "since", "not")

	predicateAfterThe = set("long term", "short term", "real time")

	verbCompounds = map[string]string{
		"setup": "set up", "workout": "work out", "layout": "lay out", "pickup": "pick up", "login": "log in",
		"logout": "log out", "signup": "sign up", "backup": "back up", "lookup": "look up", "checkout": "check out",
		"rollout": "roll out", "shutdown": "shut down", "breakdown": "break down", "cleanup": "clean up",
		"followup": "follow up", "handoff": "hand off", "buildup": "build up", "teardown": "tear down",
		"rollback": "roll back", "kickoff": "kick off", "writeup": "write up", "walkthrough": "walk through",
		"dropoff": "drop off", "startup": "start up",
	}

	// Words after which the compound is a noun modifier ("the setup process").
	nounAfterCompound = set("page", "pages", "process", "processes", "time", "script", "scripts", "screen",
		"guide", "code", "file", "files", "cost", "costs", "step", "steps", "instructions", "flow", "form",
		"button", "routine", "plan", "phase", "strategy", "tool", "tools", "job", "jobs", "table", "service",
		"company", "companies", "culture", "founder", "founders", "world", "life", "engine", "engines")
)

var britishWords = map[string]string{
	"rigor": "rigour", "vigor": "vigour", "color": "colour", "colors": "colours", "colored": "coloured",
	"colorful": "colourful", "colorless": "colourless", "coloring": "colouring", "behavior": "behaviour",
	"behaviors": "behaviours", "behavioral": "behavioural", "favor": "favour", "favors": "favours",
	"favored": "favoured", "favorite": "favourite", "favorites": "favourites", "favorable": "favourable",
	"honor": "honour", "honored": "honoured", "labor": "labour", "neighbor": "neighbour", "neighbors": "neighbours",
	"neighborhood": "neighbourhood", "flavor": "flavour", "humor": "humour", "rumor": "rumour", "harbor": "harbour",
	"endeavor": "endeavour", "armor": "armour", "savior": "saviour", "center": "centre", "centers": "centres",
	"centered": "centred", "theater": "theatre", "fiber": "fibre", "liter": "litre", "modeling": "modelling",
	"modeled": "modelled", "modeler": "modeller", "traveling": "travelling", "traveled": "travelled",
	"traveler": "traveller", "travelers": "travellers", "labeling": "labelling", "labeled": "labelled",
	"canceled": "cancelled", "canceling": "cancelling", "signaling": "signalling", "fueled": "fuelled",
	"leveling": "levelling", "counseling": "counselling", "marvelous": "marvellous", "jewelry": "jewellery",
	"defense": "defence", "offense": "offence", "catalog": "catalogue", "catalogs": "catalogues",
	"mold": "mould", "molding": "moulding", "molded": "moulded", "fulfill": "fulfil", "fulfillment": "fulfilment",
	"enroll": "enrol", "enrollment": "enrolment", "skillful": "skilful", "willful": "wilful", "plow": "plough",
	"cozy": "cosy", "aluminum": "aluminium", "analyze": "analyse", "analyzed": "analysed", "analyzes": "analyses",
	"analyzing": "analysing", "analyzer": "analyser", "paralyze": "paralyse", "paralyzed": "paralysed",
	"catalyze": "catalyse",
}

func britishMsg(orig, repl string) string { return fmt.Sprintf(`British spelling: "%s"`, repl) }

var (
	izeWord    = regexp.MustCompile(`(?i)\b([a-z]{3,})iz(e|es|ed|ing|ation|ations|er|ers|able)\b`)
	izeExclude = set("resize", "oversize", "downsize", "upsize", "undersize", "capsize", "midsize", "fullsize",
		"kingsize", "bitesize", "lifesize", "supersize")
)

// britishIze flags -ize spellings ("organize", "optimization").
func britishIze(text string) []Finding {
	var out []Finding
	for _, loc := range izeWord.FindAllStringSubmatchIndex(text, -1) {
		stem, suffix := text[loc[2]:loc[3]], text[loc[4]:loc[5]]
		if izeExclude[strings.ToLower(stem)+"ize"] {
			continue
		}
		out = append(out, Finding{Start: loc[0], End: loc[1], Message: britishMsg("", stem+"is"+suffix)})
	}
	return out
}

var (
	// Verbs that take "that" as a conjunction after a person:
	// "tell people that", "convince engineers that".
	tellVerbs = set("tell", "tells", "told", "telling", "convince", "convinces", "convinced", "convincing",
		"remind", "reminds", "reminded", "show", "shows", "showed", "shown", "teach", "teaches", "taught",
		"assure", "assures", "assured", "warn", "warns", "warned", "inform", "informs", "informed",
		"persuade", "persuades", "persuaded", "promise", "promises", "promised", "reassure", "reassures",
		"reassured", "ask", "asks", "asked", "notify", "notifies", "notified", "advise", "advises", "advised",
		"signal", "signals", "prove", "proves", "proved")

	learnedAdjective = set("helplessness", "behaviour", "behaviours", "behavior", "response", "responses",
		"model", "models", "representation", "representations", "embeddings", "weights", "parameters", "friend",
		"colleague", "scholar", "society", "societies")

	clauseStart = set("then", "so", "we", "i", "you", "they", "it", "he", "she", "this", "that", "there", "now")

	// Lowercase in Title Case unless first or last.
	titleSmall = set("a", "an", "the", "and", "but", "or", "nor", "for", "so", "yet", "as", "at", "by", "in",
		"of", "on", "per", "to", "via", "vs", "from", "into", "onto", "with", "than")

	headingMarks = regexp.MustCompile(`(?m)^(#{1,6})[ \t]+\S`)
	headingLine  = regexp.MustCompile(`(?m)^#{1,6}[ \t]+(.+?)[ \t#]*$`)
	headingWord  = regexp.MustCompile(`[A-Za-z][A-Za-z'’]*`)
)

var (
	weakOpener = regexp.MustCompile(`^(So|But|And|Also|Now|Then)\b`)
	iOpener    = regexp.MustCompile(`^I(?:'ve|'m|'d|'ll)?\b`)
	sentenceAt = regexp.MustCompile(`[.!?]["')]?\s+`)
	listMarker = regexp.MustCompile(`^[ \t]*(?:[-*+]|\d+\.)[ \t]+`)
)

// opener is a sentence-opening word and where its sentence sits.
type opener struct {
	start, end     int
	word           string
	firstParagraph bool // the first paragraph of the post, Summary or a section
	firstSentence  bool // the first sentence of the post body or Summary
}

// openers finds the sentences opening with re and reports a finding for each
// one msg returns a message for.
func openers(text string, re *regexp.Regexp, msg func(opener) string) []Finding {
	var out []Finding
	for _, o := range sentenceOpeners(text) {
		m := re.FindStringIndex(text[o.start:])
		if m == nil {
			continue
		}
		o.end, o.word = o.start+m[1], text[o.start:o.start+m[1]]
		if s := msg(o); s != "" {
			out = append(out, Finding{Start: o.start, End: o.end, Message: s})
		}
	}
	return out
}

func weakOpeners(text string) []Finding {
	var out []Finding
	for _, o := range sentenceOpeners(text) {
		m := weakOpener.FindStringIndex(text[o.start:])
		if m == nil {
			continue
		}
		word := text[o.start : o.start+m[1]]
		f := Finding{Start: o.start, End: o.start + m[1],
			Message: fmt.Sprintf(`opener "%s": you usually cut these when editing`, word)}
		if o.firstParagraph {
			f.Severity = Warning
			f.Message = fmt.Sprintf(`opener "%s" in a section's first paragraph: lead with the point`, word)
		}
		out = append(out, f)
	}
	return out
}

func headerContinuation(s string) bool {
	return strings.HasPrefix(s, "\t") || len(s)-len(strings.TrimLeft(s, " ")) == 4
}

// sentenceOpeners walks the paragraphs of masked text and returns the
// offset of each sentence's first word. A Pelican header shows up in masked
// text as indented lines (the keys are blanked) up to the first empty line;
// its Summary counts as the post's opening paragraph, as does the first
// paragraph of the body and of every section.
func sentenceOpeners(text string) []opener {
	var out []opener
	lines := splitLines(text)
	inHeader := len(lines) > 0 && strings.HasPrefix(lines[0].text, " ") && strings.TrimSpace(lines[0].text) != ""
	first, postStart := true, true
	var para []line
	flush := func() {
		if len(para) == 0 {
			return
		}
		start, end := para[0].start, para[len(para)-1].end
		p := text[start:end]
		hasSentence := strings.ContainsAny(p, ".!?")
		// Each list item starts a sentence.
		offs := []int{}
		for _, l := range para {
			if m := listMarker.FindStringIndex(l.text); m != nil {
				offs = append(offs, l.start+m[1])
			}
		}
		lead := len(p) - len(strings.TrimLeft(p, " \t\n"))
		offs = append([]int{start + lead}, offs...)
		for _, m := range sentenceAt.FindAllStringIndex(p, -1) {
			if m[1] < len(p) {
				offs = append(offs, start+m[1])
			}
		}
		sort.Ints(offs)
		for i, o := range offs {
			if i > 0 && o == offs[i-1] {
				continue
			}
			out = append(out, opener{start: o, firstParagraph: first, firstSentence: postStart && i == 0})
		}
		if hasSentence {
			first, postStart = false, false
		}
		para = nil
	}
	for _, l := range lines {
		t := strings.TrimSpace(l.text)
		switch {
		case inHeader && l.text == "":
			flush()
			inHeader, first, postStart = false, true, true
		case inHeader && t != "" && !headerContinuation(l.text):
			// A new header key: Title, then Summary. Its blanked "Key: "
			// leaves a longer indent than a continuation line's four spaces.
			flush()
			para = append(para, l)
		case t == "":
			flush()
		case strings.HasPrefix(t, "#"):
			flush()
			first = true
		default:
			para = append(para, l)
		}
	}
	flush()
	return out
}

var footnoteRef = regexp.MustCompile(`\[\^[^\]\s]+\]`)

// summarySpan returns the byte range of the Summary value in a Pelican
// header, including its indented continuation lines.
func summarySpan(src string) (start, end int, ok bool) {
	h := header(src)
	for _, l := range splitLines(h) {
		if ok {
			if !headerContinuationLine(l.text) {
				break
			}
			end = l.end
			continue
		}
		if strings.HasPrefix(l.text, "Summary:") {
			start, end, ok = l.start+len("Summary:"), l.end, true
		}
	}
	return start, end, ok
}

func headerContinuationLine(s string) bool {
	return strings.TrimSpace(s) != "" && (s[0] == ' ' || s[0] == '\t')
}

// sentenceStart matches the start of the text, a paragraph or list item, or
// the gap after a sentence's closing punctuation.
const sentenceStart = `(?:\A|[.!?]["')]?\s+|\n[ \t]*\n[ \t]*|(?m:^)[ \t]*(?:[-*+]|\d+\.)[ \t]+)`

var (
	evenConjunction = set("though", "if", "when", "so")

	sentenceEnd = regexp.MustCompile(`[.!?]+["')]?(?:\s|$)|\n[ \t]*\n`)
	maxWords    = 35
)

// longSentences flags sentences of more than maxWords words.
func longSentences(text string) []Finding {
	var out []Finding
	start := 0
	ends := append(sentenceEnd.FindAllStringIndex(text, -1), []int{len(text), len(text)})
	for _, e := range ends {
		s := text[start:e[0]]
		if n := len(strings.Fields(s)); n > maxWords {
			lead := len(s) - len(strings.TrimLeft(s, " \t\n"))
			out = append(out, Finding{Start: start + lead, End: e[0], Message: fmt.Sprintf(`long sentence (%d words): split it?`, n)})
		}
		start = e[1]
	}
	return out
}

// headingLevel flags headings other than ###, allowing deeper levels only
// directly beneath their parent: ### then ####, never ## or a skipped level.
func headingLevel(text string) []Finding {
	var out []Finding
	prev := 0
	for _, loc := range headingMarks.FindAllStringSubmatchIndex(text, -1) {
		level := loc[3] - loc[2]
		switch {
		case level < 3:
			out = append(out, Finding{Start: loc[2], End: loc[3], Message: fmt.Sprintf(`subheadings use ###, not %s`, strings.Repeat("#", level))})
			continue
		case level > 3 && level > prev+1:
			want := strings.Repeat("#", max(prev+1, 3))
			out = append(out, Finding{Start: loc[2], End: loc[3], Message: fmt.Sprintf(`heading skips a level: use %s here`, want)})
			continue
		}
		prev = level
	}
	return out
}

func codeLike(s string, start, end int) bool {
	near := func(i int) bool { return i >= 0 && i < len(s) && strings.ContainsRune("._()", rune(s[i])) }
	return near(start-1) || near(end) && (s[end] != '.' || end+1 < len(s) && unicode.IsLetter(rune(s[end+1])))
}

// headingCase flags Markdown headings that aren't in Title Case.
func headingCase(text string) []Finding {
	var out []Finding
	for _, loc := range headingLine.FindAllStringSubmatchIndex(text, -1) {
		start, end := loc[2], loc[3]
		h := text[start:end]
		words := headingWord.FindAllStringIndex(h, -1)
		fixed := []byte(h)
		changed := false
		for i, w := range words {
			word := h[w[0]:w[1]]
			// Leave names like macOS, iPhone and gRPC, and code like
			// dict.setdefault or snake_case, alone.
			if strings.IndexFunc(word[1:], unicode.IsUpper) >= 0 || codeLike(h, w[0], w[1]) {
				continue
			}
			first, last := i == 0, i == len(words)-1
			afterColon := i > 0 && strings.Contains(h[words[i-1][1]:w[0]], ":")
			small := titleSmall[strings.ToLower(word)] && !first && !last && !afterColon
			if small || unicode.IsUpper(rune(word[0])) {
				continue
			}
			fixed[w[0]] = byte(unicode.ToUpper(rune(word[0])))
			changed = true
		}
		if changed {
			out = append(out, Finding{Start: start, End: end, Message: fmt.Sprintf(`Title Case: "%s"`, fixed)})
		}
	}
	return out
}

var (
	// Singular nouns that can't follow "these" or "many". A true value marks
	// nouns that are also verbs ("these result in"), which need a following
	// "are" or similar before they are flagged.
	singularNouns = map[string]bool{
		"situation": false, "case": false, "problem": false, "issue": false, "system": false, "component": false,
		"example": false, "scenario": false, "idea": false, "thing": false, "reason": false, "type": false,
		"kind": false, "sort": false, "tool": false, "team": false, "engineer": false, "developer": false,
		"user": false, "company": false, "feature": false, "decision": false, "mistake": false, "failure": false,
		"method": false, "rule": false, "task": false, "meeting": false, "skill": false, "post": false,
		"number": true, "test": true, "result": true, "question": true, "change": true, "process": true,
		"project": true, "function": true, "value": true, "cause": true, "plan": true, "need": true,
	}
	pluralVerb = set("are", "were", "have")

	// Words that can't be the adjective in "those unforeseen situation".
	notAdjective = set("a", "an", "the", "each", "every", "one", "no", "any", "my", "your", "our", "their", "its",
		"his", "her", "make", "made", "solve", "just")

	pluralDet = re(`(?i)\b(these|those|many|several|various|multiple)(?: ([a-z-]+))? (` + nounAlternatives() + `)\b(?: ([a-z]+))?`)
)

func nounAlternatives() string {
	var out []string
	for n := range singularNouns {
		out = append(out, n)
	}
	sort.Strings(out)
	return strings.Join(out, "|")
}

// pluralDeterminer flags a singular noun after a plural determiner: "those
// unforeseen situation". A following noun means the match is a modifier
// ("those problem areas"), so only function words or punctuation may follow.
func pluralDeterminer(text string) []Finding {
	var out []Finding
	for _, loc := range pluralDet.FindAllStringSubmatchIndex(text, -1) {
		group := func(i int) string {
			if loc[2*i] < 0 {
				return ""
			}
			return strings.ToLower(text[loc[2*i]:loc[2*i+1]])
		}
		adj, noun, next := group(2), group(3), group(4)
		if notModified[adj] || notAdjective[adj] || next != "" && !notModified[next] && !pluralVerb[next] {
			continue
		}
		if singularNouns[noun] && !pluralVerb[next] {
			continue
		}
		if next == "" && loc[7] < len(text) && text[loc[7]] == '-' {
			continue // "these type-safe languages"
		}
		out = append(out, Finding{Start: loc[6], End: loc[7], Message: fmt.Sprintf(`"%s" needs a plural: "%s"`, group(1), plural(noun))})
	}
	return out
}

func plural(noun string) string {
	switch {
	case strings.HasSuffix(noun, "ny"):
		return strings.TrimSuffix(noun, "y") + "ies"
	case strings.HasSuffix(noun, "ss"):
		return noun + "es"
	}
	return noun + "s"
}

var (
	// "override of their electronic doors were": the verb has agreed with
	// the nearest noun rather than the subject.
	distantVerb = re(`(?i)(?:\b([a-z']+) )?\b(?:the|a|an|this|that|each|every) (?:[a-z-]+ )?([a-z-]+) of ((?:[a-z-]+ ){0,2})[a-z]+[^su\W]s (are|were|have)\b`)

	nounDeterminer = set("the", "a", "an", "this", "that")

	// Quantities and collectives, which can take a plural verb: "a number of
	// users are", "the latest cohort of students are".
	quantityNouns = set("number", "majority", "minority", "lot", "couple", "handful", "range", "variety", "rest",
		"set", "group", "bunch", "series", "pair", "few", "half", "quarter", "third", "fraction", "part", "some", "most", "all", "many",
		"team", "cohort", "generation", "crowd", "class", "army", "family", "mix", "list", "collection", "host", "selection", "myriad", "plethora", "percentage", "proportion",
		"remainder", "bulk", "best", "worst", "first", "last", "kind", "type", "sort", "ton", "load", "one", "any", "none", "each", "both")

	// After these the noun isn't the subject: "doors at the back of the
	// buses are", "the start and the end of the loops are".
	notSubjectAfter = set("at", "on", "in", "of", "by", "to", "for", "from", "with", "and", "or", "near", "under",
		"over", "behind", "above", "below", "about", "into", "through", "across", "around", "like", "as", "than",
		"if", "wish", "though", "after", "before", "during", "without", "within", "between")
)

// newClause reports whether the words between "of" and the plural noun start
// another clause: "a discussion of CAP since databases have".
func newClause(words string) bool {
	for _, w := range strings.Fields(strings.ToLower(words)) {
		if notModified[w] && !nounDeterminer[w] {
			return true
		}
	}
	return false
}

// distantSubject flags a singular subject whose verb agrees with a plural
// noun after "of".
func distantSubject(text string) []Finding {
	var out []Finding
	for _, loc := range distantVerb.FindAllStringSubmatchIndex(text, -1) {
		prev := ""
		if loc[2] >= 0 {
			prev = strings.ToLower(text[loc[2]:loc[3]])
		}
		noun := strings.ToLower(text[loc[4]:loc[5]])
		if quantityNouns[noun] || strings.HasSuffix(noun, "s") || notSubjectAfter[prev] || strings.HasSuffix(prev, "ing") {
			continue
		}
		if newClause(text[loc[6]:loc[7]]) {
			continue
		}
		verb := strings.ToLower(text[loc[8]:loc[9]])
		fix := map[string]string{"are": "is", "were": "was", "have": "has"}[verb]
		out = append(out, Finding{Start: loc[8], End: loc[9], Message: fmt.Sprintf(`the subject is "%s": use "%s", or make it plural`, noun, fix)})
	}
	return out
}

var wordRe = regexp.MustCompile(`[A-Za-z']+`)

var repeatOK = set("that", "had", "is", "do", "very", "bye", "ha", "no", "so")

func repeatedWord(text string) []Finding {
	var out []Finding
	locs := wordRe.FindAllStringIndex(text, -1)
	for i := 1; i < len(locs); i++ {
		a, b := locs[i-1], locs[i]
		gap := text[a[1]:b[0]]
		w := strings.ToLower(text[b[0]:b[1]])
		if strings.TrimSpace(gap) != "" || strings.Count(gap, "\n") > 1 || repeatOK[w] {
			continue
		}
		if strings.ToLower(text[a[0]:a[1]]) == w {
			out = append(out, Finding{Start: a[0], End: b[1], Message: fmt.Sprintf(`repeated word "%s"`, w)})
		}
	}
	return out
}

// re compiles a pattern in which a literal space matches any run of
// whitespace, so phrases match across hard-wrapped lines.
func re(p string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(p, " ", `\s+`))
}

// find reports the span of submatch group for each match of expr. msg gets
// the submatches with whitespace collapsed; returning "" skips the match.
func find(expr string, group int, msg func(m []string) string) func(string) []Finding {
	r := re(expr)
	return func(text string) []Finding {
		var out []Finding
		for _, loc := range r.FindAllStringSubmatchIndex(text, -1) {
			m := make([]string, len(loc)/2)
			for i := range m {
				if loc[2*i] >= 0 {
					m[i] = collapse(text[loc[2*i]:loc[2*i+1]])
				}
			}
			if s := msg(m); s != "" {
				out = append(out, Finding{Start: loc[2*group], End: loc[2*group+1], Message: s})
			}
		}
		return out
	}
}

// substitute flags whole-word occurrences of the table's keys. Unless
// caseSensitive, matching ignores case and the replacement keeps an
// initial capital.
func substitute(table map[string]string, caseSensitive bool, msg func(orig, repl string) string) func(string) []Finding {
	keys := make([]string, 0, len(table))
	for k := range table {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	alts := make([]string, len(keys))
	for i, k := range keys {
		alts[i] = regexp.QuoteMeta(k)
	}
	expr := `\b(?:` + strings.Join(alts, "|") + `)\b`
	if !caseSensitive {
		expr = "(?i)" + expr
	}
	r := re(expr)
	return func(text string) []Finding {
		var out []Finding
		for _, loc := range r.FindAllStringIndex(text, -1) {
			orig := collapse(text[loc[0]:loc[1]])
			key := orig
			if !caseSensitive {
				key = strings.ToLower(orig)
			}
			repl, ok := table[key]
			if !ok || partOfName(text, loc[1]) {
				continue
			}
			if !caseSensitive {
				if r, _ := utf8.DecodeRuneInString(orig); unicode.IsUpper(r) {
					repl = strings.ToUpper(repl[:1]) + repl[1:]
				}
			}
			out = append(out, Finding{Start: loc[0], End: loc[1], Message: msg(orig, repl)})
		}
		return out
	}
}

// partOfName reports whether the word ending at end continues as a command
// or file name, like "docker-compose", "redis/redis" or "python.org".
func partOfName(text string, end int) bool {
	if end >= len(text) {
		return false
	}
	switch text[end] {
	case '-', '/', '_':
		return true
	case '.':
		return end+1 < len(text) && unicode.IsLetter(rune(text[end+1]))
	}
	return false
}

func all(checks ...func(string) []Finding) func(string) []Finding {
	return func(text string) []Finding {
		var out []Finding
		for _, c := range checks {
			out = append(out, c(text)...)
		}
		return out
	}
}

func msg(s string) func([]string) string { return func([]string) string { return s } }

func set(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}
