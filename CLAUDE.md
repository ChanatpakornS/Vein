You're running in MacOS

- `.claude/settings.json` registers a `PreToolUse` hook on `Edit` and `Write`.
  `.claude/hooks/enforce_ai_skills.py` reads the capabilities table in
  `AGENTS.md`, matches the target filename, and injects the matching standards
  file into context — once per session per skill, then a short reminder. It
  never blocks a call, and a missing skill file only produces a warning.
- The hook fires on `Edit` and `Write` only. Editing a file through `Bash`
  bypasses it, so load the skill yourself when you do that.
- Role definitions live in `.claude/agents/`, so they register as subagents.
  Dispatch them by name with the `Agent` tool: `code-onboarding`,
  `code-improver`, `sql-tester`, and the workflow roles `system-designer`,
  `developer`, `qa-tester`, `business-analyst`. Their refusals are part of the
  definition; do not override them from the call site.
- "Start implementing" means the `implement` skill
  (`.claude/skills/implement/SKILL.md`). The main session orchestrates it,
  because subagents cannot start subagents or ask the user anything, and it
  stops at the design gate (once per plan) and the story gate (once per
  story).
- Skills live in `.claude/skills/<name>/SKILL.md` and register under their
  frontmatter `name`, so `go-standards` is invocable with the `Skill` tool. You
  rarely need to invoke it — the hook already injects it on the first `.go`
  edit of a session.
- `docs` lives as knowledge wiki, memory and library