# AGENTS.md

Operating instructions for every AI agent working in this repository. This file
is canonical. Tool-specific entry points point here instead of restating
anything, so the rules exist once.

Host environment: Linux, macOS, or WSL. Assume a POSIX shell.

## What this repository is

A template. It carries the harness — an agent instruction layer and a
documentation pipeline — and no application code. `src/` is empty on purpose;
the project built on this template fills it.

The harness lives under `.claude/` so that Claude Code registers its agents,
skills, hooks, and settings with no extra wiring. Nothing inside is
Claude-only: every file is plain Markdown that any agent can read, and the
paths below are the contract for all of them.

## Directory contract

| Path | Holds | You may |
|------|-------|---------|
| `.claude/skills/` | Language and domain standards, loaded on demand | add, edit |
| `.claude/agents/` | Role definitions for delegated work | add, edit |
| `.claude/schema/` | Templates for documents you write | change by decision only |
| `.claude/hooks/` | Scripts that enforce this file | change by decision only |
| `.claude/settings.json` | Which hook runs on which tool | change by decision only |
| `.claude/scripts/` | Tools the workflow runs, such as the AC coverage report | add, edit |
| `docs/index.md` | The documentation protocol | change by decision only |
| `docs/raw/` | Unprocessed source material | add and read, never edit |
| `docs/wiki/` | Synthesized knowledge | edit, keep consistent |
| `docs/stories/` | Approved stories with acceptance criteria, and their reviews | change a story only through a recorded decision |
| `docs/plans/` | Roadmaps and implementation plans | edit through the system-designer step |
| `docs/ticket/` | One file per ticket, `VEIN-NNN-<slug>.md` | written by the workflow's orchestrator only |
| `src/` | Project source code | add, edit |

## Capabilities layer

Before editing a file, load the standards for its type and follow them:

| File pattern | Load this context |
|--------------|-------------------|
| `*.go` | `.claude/skills/go-standards/SKILL.md` |
| `*.sql` | `.claude/skills/sql-standards/SKILL.md` |
| `*.ts` | `.claude/skills/typescript-standards/SKILL.md` |
| `*.tsx` | `.claude/skills/typescript-standards/SKILL.md` |
| `*.css` | `.claude/skills/frontend-design/SKILL.md` |

Rules:

- Load a skill file the first time a task touches a matching file, and keep it
  in mind for every later edit to that file type in the same task.
- A task spanning several file types loads every matching skill.
- A task that builds a screen or changes how one looks also loads
  `.claude/skills/frontend-design/SKILL.md`, though its files are `.tsx`:
  the hook injects only the first matching row.
- No matching row means no standards file exists yet. Proceed on general best
  practice and say in your reply that a skill file is missing.
- Add a file type by writing `.claude/skills/<name>-standards/SKILL.md` and
  adding a row above. The table is the configuration.
- A skill file opens with YAML frontmatter carrying `name` and `description`,
  then the standards themselves. The frontmatter is what lets Claude Code
  register the skill and invoke it by name; the table is what gets it loaded
  before an edit. Both read the same file.

Two ways the table gets loaded:

- **Claude Code** runs `.claude/hooks/enforce_ai_skills.py` before every `Edit`
  and `Write`. It matches the target filename against the rows and injects the
  skill file as context, once per session per skill. It never blocks a call.
- **Every other agent** has no such hook. Read the matching skill file yourself
  before your first edit. This is your responsibility, not the harness's.

The hook finds rows with a regular expression that matches any table row whose
first two cells are both wrapped in backticks. Keep that shape exclusive to the
table above. Elsewhere in this file, never backtick two adjacent cells, or the
hook will read that row as a skill mapping.

## Delegated roles

`.claude/agents/` holds role definitions. Read one and adopt it when a task
matches its purpose:

| Role | Use it for | Definition |
|------|------------|------------|
| code-onboarding | Explaining what unfamiliar code does and why it exists | `.claude/agents/code-onboarding.md` |
| code-improver | Reviewing code that works and proposing concrete improvements | `.claude/agents/code-improver.md` |
| sql-tester | Writing SQL setup, fixture, verification, and teardown scripts | `.claude/agents/sql-tester.md` |
| system-designer | Writing or re-checking a plan and proposing its tickets (workflow step 1) | `.claude/agents/system-designer.md` |
| developer | Implementing one ticket test-first and committing it (workflow step 3) | `.claude/agents/developer.md` |
| qa-tester | Proving one ticket against its ACs and returning PASS or FAIL (workflow step 4) | `.claude/agents/qa-tester.md` |
| business-analyst | Drafting the story review for the human story gate (workflow step 6) | `.claude/agents/business-analyst.md` |

Each definition states its input, procedure, output format, refusals, and stop
condition. Follow all five. The refusals are the point — a role that reviews
code does not edit it, and a role that writes SQL does not run it.

Claude Code registers these as subagents and can dispatch them by name. No
other tool does. If yours supports delegation, hand it the definition's body as
the subagent's instructions; otherwise read the file and act in that role
yourself. The definition is the contract either way.

Add a role by writing `.claude/agents/<name>.md` in the same shape and adding a row
above.

## Document templates

`.claude/schema/docs/` holds the shape of the documents the delivery workflow
writes, numbered in the order they are produced: story (`01_story.md`),
system design (`02_feature.md`), ticket (`03_task.md`), and story review
(`04_review.md`). Read the matching template before writing one of those
documents and follow its headings. `.claude/schema/docs/index.md` says where
each lands and defines the ticket fields.

## Delivery workflow

When the user says "start implementing", run the workflow in
`.claude/skills/implement/SKILL.md`. In Claude Code it is the `implement`
skill; any other agent reads that file and follows it. In short:

1. **System design.** `system-designer` writes or re-checks the next plan of
   the story and proposes one ticket per plan task, each mapped to the ACs it
   delivers.
2. **Design gate (human), once per plan.** No ticket is created and no code is
   written before the human approves the ticket list.
3. **Tickets.** The orchestrator writes `docs/ticket/VEIN-NNN-<slug>.md`.
   `NNN` is a repository-wide running number from 001, never reused.
4. **Per ticket:** `developer` implements test-first and commits; `qa-tester`
   proves the ticket against its ACs; `code-improver` reviews the diff.
   Blocking findings go back to the developer, for 3 rounds at most before
   the human is asked.
5. **Business analysis.** When every plan of the story is done,
   `business-analyst` drafts the story review in `docs/stories/`.
6. **Story gate (human), once per story.** The human accepts or rejects the
   story.

AC coverage is the test gate. A test proves an AC when its name carries the AC
id (`t.Run("AC-24/...")` or `TestAC24...`).
`python3 .claude/scripts/ac_coverage.py --story <story> --run --check` reports
each AC as pass, partial, untracked, deferred, fail, skipped, missing or not
started.
Line coverage is reported, but it is not the gate.

## Documentation pipeline

Everything under `docs/` follows the protocol in
[`docs/index.md`](docs/index.md). Read it before touching
`docs/`. In short: `docs/raw/` is read-only source material, `docs/wiki/` is
synthesized knowledge with one concept per page, `docs/wiki/index.md` is the
entry point, and `docs/wiki/log.md` is an append-only changelog.

## Tool entry points

Agents look for their instructions under different filenames. Every one of them
must resolve to this file.

| Tool | Entry point | Wiring |
|------|-------------|--------|
| Codex CLI, Jules, Zed, recent Cursor | AGENTS.md | reads this file directly |
| Claude Code | CLAUDE.md | imports this file |
| Gemini CLI | GEMINI.md | needs a pointer |
| GitHub Copilot | .github/copilot-instructions.md | needs a pointer |
| Aider | CONVENTIONS.md | needs a pointer |

Entry-point names change between releases. Verify the one your tool uses before
trusting this table.

A pointer is a symlink, so the content cannot drift:

```sh
ln -s AGENTS.md GEMINI.md
mkdir -p .github && ln -s ../AGENTS.md .github/copilot-instructions.md
```

Where symlinks are unavailable, write a one-line file that says to read
`AGENTS.md`, and never put rules in it.

## Adding a tool to the harness

1. Find the filename that tool reads.
2. Point it at this file by symlink, or by a one-line pointer.
3. If the tool can run something before an edit, wire it to the capabilities
   table the way `.claude/hooks/enforce_ai_skills.py` does. If it cannot, the
   tool loads skills by hand and nothing else changes.
4. Put tool-specific setup in that tool's own file. This file stays
   tool-agnostic.
