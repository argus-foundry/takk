---
name: board-usage
description: Use when you need a human's decision, want to surface information, hand the human an action, or track future work. Explains which kind of board item to post, how to word a decision, and how to read, act on and acknowledge the answers.
---

# Board usage

The board is where you leave things for a human and get their answers back. Post to it instead of stopping to ask in chat when the human may not be watching, or when the answer should outlive this session.

Use the board MCP tools for every board operation. Never call the board through `curl` or raw HTTP.

## Opening the board for the human

When the human asks you to "open the board" or "open Decide", run `"${CLAUDE_PLUGIN_ROOT}/scripts/board-cli.sh" open` with Bash from the project directory. Do not use raw HTTP or a hand-built URL. The command starts the service if needed and opens a fresh one-use link itself. Never print, log, store or reuse the review link, and never add `--print`. If the command says it could not open a browser, tell the human to run the board CLI's `open` command in their own terminal.

If the board tools are not available in this session (and the server's instructions do not say the plugin is disabled, in which case leave the board alone), stop looking for another way in: tell the human to run `/reload-plugins` in Claude Code. If the CLI has not been set up yet, they run this plugin's `quickstart` skill first. Never run the CLI's `mcp` command by hand or script around the tools.

If a board tool reports a setup error, run `./start.sh` from the service checkout or invoke this plugin’s `quickstart` skill, then retry the tool.

## Choose a kind

The human decides which kinds exist and writes, for each one, when and how to use it. The board server sends that guidance in its instructions when your session starts. Follow it. The list can change during a session, so call `board_kinds` when you are unsure or a post is rejected: it shows the kinds enabled on the board right now, with their current guidance and fields.

Typical kinds, as examples only (the instructions and `board_kinds` are the truth, and the human may have turned some off or added others):

- **decision**: a choice only the human can make, and your work depends on it. Post it, then keep going on whatever the choice does not block.
- **fyi**: information the human should see but need not act on. A finding, a risk, a completed milestone.
- **action**: a concrete step only the human can take, such as granting access, running a command on their machine or approving a purchase.
- **todo**: future work you are tracking, with its trigger or readiness.

Use a custom kind only for what its guidance says. If a post is rejected because a kind is turned off, pick another kind that fits or tell the human.

## Word a decision

- Subject: the question, in one line, ending in a question mark.
- Body: the situation first, in plain words. State what you observed and what is blocked. Skip implementation detail the human does not need.
- Give 2 to 4 options. Each needs a short label and what happens if it is chosen, including the main downside.
- Name one recommended option and give the one-line reason. Do not hedge.
- Put the options in `fields.options`, an object (not an array) with the choices under `options`, so the human can choose with one click:

```json
{"kind": "decision", "subject": "Ship the migration tonight?", "body": "The migration is ready; the team is offline until Monday.",
 "fields": {"options": {
   "options": [
     {"id": "ship", "label": "Ship tonight", "summary": "Runs at 22:00", "upside": "Done early", "downside": "Little time to watch it"},
     {"id": "wait", "label": "Wait until Monday", "summary": "Runs with the team online", "upside": "Safer", "downside": "Two more days"}],
   "recommended": "wait", "reason": "We can watch it."}}}
```

Each `id` is up to 40 letters, digits and hyphens, starting with a letter or digit (not `other`), each `label` is required, 2 to 4 options, and `recommended` is one of the ids. `board_kinds` shows this shape on the options field. A rejection names the property that is wrong.

Mind the quoting. Never put a double quote inside a subject, body or option text: write `'real product'` or use curly quotes, because one unescaped double quote makes the whole call unparseable and nothing is posted.

One decision per item. Several unrelated questions are several items.

## Formatting

Bodies stay short and easy to scan. Markdown is there when it helps the human read faster; none of it is required.

The item body renders this GitHub-style Markdown. So do Markdown files previewed from a local path.

| Use | For |
|---|---|
| `**bold**`, `*italic*`, `_italic_`, `~~struck~~` | The one or two words that matter |
| `-`, `1.`, `- [x]`, nested lists, indented paragraphs and code under an item | Steps, findings, checklists |
| `#` headings (or `===` and `---` under a line), `---` rules | Longer bodies with parts |
| Pipe tables with `:--`, `:-:`, `--:` alignment | Comparing several things on several points |
| Backticks, fenced blocks (backticks or `~~~`), four-space indented code | Commands, output, identifiers |
| `[label](url)`, `[label][ref]` with `[ref]: url`, `<url>`, bare URLs, `www.` and email addresses | Links (http, https and mailto only) |
| Local paths, plain or in backticks | Files the human can open |
| `> quote`, and `> [!NOTE]`, `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]`, `[!CAUTION]` | Quoting, or one thing that must not be missed |
| `<details><summary>Title</summary>` … `</details>`, each tag on its own line | Evidence most readers can skip |
| `text[^1]` with `[^1]: note` | Sources and asides |
| `<kbd>`, `<sub>`, `<sup>`, `<br>`, two trailing spaces, `\*` escapes, `&rarr;` entities | Small touches |

Subjects, option text and reasons are single fields: they render the inline formats (emphasis, code, links, tags) but no blocks, reference links or footnotes.

Not rendered:

- Other HTML, and the tags above when they carry attributes, show as text.
- Images never load. `![alt](url)` becomes a link; `![alt](/absolute/path.png)` opens in the file viewer.
- Relative links and other link schemes show as text.
- No math, Mermaid, syntax colouring, emoji `:shortcodes:` (type the emoji), `==highlight==`, definition lists, or `#123` and `@name` linking.
- A quote ends at the first line without `>`.

Emphasis is narrower than on GitHub:

- `**bold**` and `~~struck~~` need text on one line with no `*` (or `~`) inside.
- `*italic*`, `_italic_` and `~struck~` need a space or bracket before, punctuation or a space after, a letter or digit at both ends and no `*`, `_`, `~` or backtick inside. `_italic_` works inside bold; there is no other nesting. `__bold__` shows as written, and `***both***` shows `*both*` in bold.

Put code in backticks. `count(*)`, `snake_case`, globs and paths are left alone, but code can have the italic form, as in `int *p, char* q`, and `**` pairs match as before, as in `f(**a, **b)`.

## Word an action

Set `fields.blocking` to `true` when work is stuck until the human acts, or `false` when the step can wait. Put a command in `fields.command` and a condition in `fields.trigger`. On a blocking action the trigger only describes the condition; on a non-blocking action or a todo the item waits until the trigger is met.

## A sent-back action or todo

The human can send an action, or a todo they have not started, back instead of doing it: "I can't do this because…". The notice says `SENT BACK, NOT done`, the receipt result is `sent_back`, and the item stays unresolved with `sent_back` holding the reason (note, annotations, images). It no longer counts as waiting on the human. It is waiting on you.

**Never treat a sent-back item as done.** The step did not happen, and a sent-back todo was not started, so do not begin the work on the old wording.

1. Read the reason with `board_receipt`, and fetch any images.
2. Pick one:
   - **Rewrite** it with `board_update` so it deals with the reason. Any change you make returns it to the human as open and unread.
   - **Replace** it: post the new item, then close the old one with `board_resolve` and `dismiss`.
   - **Resolve** it with `done` only if the step was completed another way, or `dismiss` if it is no longer needed. Say why in the note or in an fyi.
3. Acknowledge the notice.

The human can still change their mind: mark a sent-back action Done, or start, finish or drop a sent-back todo. You will get a new notice.

## Post, update, check

- `board_post` creates an item. Use `board_list` to see what is already open before posting, so you do not ask twice.
- `board_update` edits one of your items. Pass the `expected_revision` you last saw. If it conflicts, re-read with `board_list` and try again.
- When you materially change an item the human may be reviewing, especially a decision, set `change_note` to what changed and why in a sentence or two. The human sees it beside the previous version.
- A decision the human already answered is closed. If new information could change the answer, edit it with `reopen_answered: true`. It returns to the human's queue and the old answer is shown as stale. Do not act on the old answer while the decision is reopened.
- Never use `board_resolve` to answer your own decision. Resolving is how the human's answer is recorded.

## Read answers, act, acknowledge

1. Call `board_answers` with the board id. Add `wait_seconds` (at most 30) only when you have nothing else to do.
2. Each pending notice names the items answered. Read the full feedback with `board_receipt`. A comment can leave the item open, a sent-back action or todo was not done (see above), and annotations on option text matter. Fetch relevant images with `board_receipt_attachment` using the receipt identifiers and attachment ID.
3. Do what the answer says.
4. Call `board_acknowledge` with the notice ids you handled. Do this after you act, not before. Acknowledge only what you handled. Anything unacknowledged stays in your inbox, so it is never lost.

A notice appearing again after a restart is normal and means it was not acknowledged.
