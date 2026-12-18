# bloglint

A prose linter for Markdown blog posts. It catches the grammar, spelling and
style mistakes that keep turning up in [my blog](https://s3bw.github.io/writes/):
comma splices, it's/its, missing hyphens, US spellings and so on.

Rules match across hard-wrapped lines. Code blocks, inline code, URLs, HTML
and Pelican metadata (except `Title` and `Summary`) are ignored.

## Install

    go install github.com/s3bw/bloglint@latest

## Usage

    bloglint content/                  # lint every .md file under content/
    bloglint post.md                   # file:line:col: severity rule: message  (matched text)
    bloglint -stats content/           # count findings per rule
    bloglint -style content/           # also run the house-style rules
    bloglint inprogress/               # drafts also get the editing-habit rules
    bloglint -habits content/          # run the editing-habit rules anywhere
    bloglint -only its,spelling post.md
    bloglint -disable proper-noun post.md
    bloglint -format json - < post.md  # read stdin, write JSON (used by Neovim)
    bloglint -list-rules

It exits with 1 if anything was found, 0 if the files are clean and 2 on error.

## Rules

| Rule              | Severity | Catches                                              |
|-------------------|----------|------------------------------------------------------|
| `comma-splice`    | warning  | "in a map, however this isn't...", "fail, instead we" |
| `its`             | error    | "got it's start", "at it's finest", "who's outcome"  |
| `intro-comma`     | warning  | "However if you...", "For example we..."             |
| `semicolon`       | warning  | "Finally;", "The truth is;", ";" before a list       |
| `hyphen-compound` | warning  | "a high level design", "take home task"              |
| `split-word`      | error    | "straight forward", "through-out", "now-a-days"      |
| `verb-compound`   | warning  | "need to setup", "they workout"                      |
| `agreement`       | warning  | "There's two ways", "those situation", "the state of the tests are" |
| `time-possessive` | error    | "an hours drive", "two weeks notice"                 |
| `redundant-unit`  | error    | "20% percent", "$5 dollars"                          |
| `idiom`           | error    | "came under heat", "case and point"                  |
| `apostrophe`      | error    | "want's", "this let's you"                           |
| `possessive`      | hint     | "the teams ability"                                  |
| `then-than`       | error    | "better then"                                        |
| `advice`          | error    | "their advise", "I would advice"                     |
| `that-who`        | warning  | "Engineers that avoid failure"                       |
| `closed-compound` | warning  | "code base", "team mate"                             |
| `phrasal-hyphen`  | warning  | "come-up with", "need to set-up"                     |
| `heading-level`   | warning  | `##` subheadings; `####` not nested under `###`      |
| `summary-footnote`| error    | A `[^1]` footnote reference in the Summary            |
| `bare-url`        | warning  | A plain URL, which Markdown doesn't make clickable   |
| `category`        | error    | Category not in `bloglint.json`, or a comma list     |
| `tags`            | warning  | Tags not lowercase-hyphenated, duplicated, or not in `bloglint.json` |
| `parenthetical`   | warning  | Long (asides like this one) → use a footnote         |
| `weak-opener`     | info     | Sentences opening "So", "But", "Also", "Now"… (a warning in a section's first paragraph) |
| `i-first-sentence`| error    | A post or its Summary opening with "I"               |
| `spelling`        | error    | recieve, habbit, tricker, dependant...               |
| `proper-noun`     | warning  | python, Github, kubernetes, "twitch streamer"...     |
| `british`         | warning  | color, modeling, -ize (not in quotes or blockquotes) |
| `repeated-word`   | error    | "good be be familiar"                                |

### Categories and tags

`bloglint.json`, in the blog root or any directory above a post, lists what
a post may use:

```json
{
  "categories": ["Engineering", "Algorithms", "Leadership", "AI", "Career", "Life"],
  "tags": ["ai", "algorithms", "chess", "data-structures", "python", "teams"]
}
```

Variants of a listed tag get a suggestion ("team" → "teams",
"datastructures" → "data-structures"). For a genuinely new tag, add it to
the list. Without a config, only a tag's shape and comma-separated
categories are checked.

### House style

These enforce choices rather than catch mistakes, so they only run with
`-style` (or when named in `-only`).

| Rule              | Severity | Enforces                                             |
|-------------------|----------|------------------------------------------------------|
| `heading-case`    | info     | Headings in Title Case ("Setting Up the Board")      |
| `learnt`          | info     | "learnt", not "learned"                              |
| `oxford-comma`    | info     | No serial comma ("a, b and c")                       |

### Editing habits

Found by comparing 15 drafts in `inprogress/` with their published
versions: these are the patterns I cut most when editing. They run on files
under an `inprogress/` directory (or everywhere with `-habits`), as hints
for a self-edit pass.

| Rule            | Cut when editing | Flags                                     |
|-----------------|------------------|-------------------------------------------|
| `i-opener`      | −66%             | Sentences opening "I", "I've", "I'm"      |
| `filler`        | −32%             | also, even, just, really, very, actually… |
| `dash-aside`    | −29%             | A spaced hyphen used as a dash            |
| `long-sentence` | −16%             | Sentences over 35 words                   |

## Silencing a finding

Put a Markdown comment on its own line. Pelican's Markdown treats it as a
link definition and strips it from the page:

    [//]: # (bloglint-disable-file british,proper-noun)

    [//]: # (bloglint-disable-next-paragraph its)
    A paragraph that gets flagged.

In the middle of a paragraph, a `[//]: #` line splits it in two, so prefer
`disable-next-paragraph` above it. `disable-next-line` works too. HTML
comments also work, including at the end of a line, but they end up in the
page source:

    A sentence that gets flagged. <!-- bloglint-disable-line -->

With no rule names listed, every rule is turned off.

## Neovim

This uses [nvim-lint](https://github.com/mfussenegger/nvim-lint). Lint the
buffer through stdin so that unsaved edits get checked too, and pass its
file name so drafts get the editing-habit rules:

```lua
lint.linters.bloglint = {
  cmd = "bloglint",
  stdin = true,
  args = {
    "-style", "-format", "json",
    "-stdin-filename", function() return vim.api.nvim_buf_get_name(0) end,
    "-",
  },
  ignore_exitcode = true,
  parser = function(output)
    local ok, results = pcall(vim.json.decode, output)
    if not ok or type(results) ~= "table" then
      return {}
    end
    local severities = {
      error = vim.diagnostic.severity.ERROR,
      warning = vim.diagnostic.severity.WARN,
      info = vim.diagnostic.severity.INFO,
      hint = vim.diagnostic.severity.HINT,
    }
    local diagnostics = {}
    for _, r in ipairs(results) do
      table.insert(diagnostics, {
        lnum = r.line - 1,
        col = r.col - 1,
        end_lnum = r.end_line - 1,
        end_col = r.end_col - 1,
        severity = severities[r.severity],
        code = r.rule,
        message = r.message,
        source = "bloglint",
      })
    end
    return diagnostics
  end,
}
lint.linters_by_ft.markdown = { "bloglint" }
```

## Adding a rule

Rules live in `lint/rules.go`. Most are one call to `find` (a regex plus a
message function) or `substitute` (a word-for-word table). A space in a
pattern matches any whitespace, including line breaks. Add positive and
negative examples to `lint/lint_test.go`, then run it across the blog to
check for false positives:

    go test ./... && go run . -stats ~/sebastien.docs/pelican_blog/content
