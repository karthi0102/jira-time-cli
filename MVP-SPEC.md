# MVP Spec: Jira Time CLI

> Stage 2 output. Emitted by validate-idea on a GO verdict. This is the contract the
> project build (Claude Code) consumes.

- **Slug:** `jira-time-cli`
- **Verdict:** GO (repositioned — see below)
- **Derived from:** `BRIEF.md` (2026-07-11)

## Positioning correction (from validation)

The brief's claim "generic Jira CLIs treat worklogs as an afterthought" is partially
false: [ankitpokhrel/jira-cli](https://github.com/ankitpokhrel/jira-cli) already does
`jira issue worklog add ISSUE-1 "2h 30m" --no-input` with backdated start times, and
worklog list/edit/delete is in progress there. A plain "log time from terminal" tool
is a solved problem and will not be adopted.

The real gap: **"where did my week go"** — a timesheet view of *my* worklogs across
issues (daily/weekly totals, spot missing days, fix mistakes). Jira's UI buries this,
jira-cli doesn't lead with it, and Tempo charges for it. This tool is worklog-FIRST:
the timesheet is the product, logging is the verb.

## What this MVP must prove

Falsifiable claim: developers who must log time daily will adopt a worklog-only CLI
over jira-cli's worklog subcommand because the timesheet view + fast backfill saves
them real time. Signal: within 4 weeks of publishing, ≥25 installs from strangers AND
≥3 pieces of unsolicited feedback (issue, PR, or "I use this daily" comment). Fewer →
shelve or keep as personal tool.

## In scope

- `auth` — site URL + email + API token; token in OS keychain, config in `~/.config/`.
  After credential check, fetches available boards (`/rest/agile/1.0/board`), user
  picks one; `boardId` + board name stored in config.
- `board` — list boards and switch the active one (multiple boards exist; re-runs the
  same picker as `auth`).
- `log <ISSUE-KEY> <duration> [comment]` — flags: `--date yesterday|2026-07-10`,
  `--at 14:00`. Duration parser: `2h`, `1h30m`, `90m`, `0.5h`.
- `log` (no args) — interactive mode: shows active sprint name + dates for the
  configured board (`/rest/agile/1.0/board/{id}/sprint?state=active`), lists sprint
  issues (key + summary) for selection, then a date stepper — defaults to today,
  ←/→ decrements/increments one day, includes Sat/Sun, always displays day name
  (e.g. `Sat 2026-07-11`) — then duration + optional comment prompts.
- `week` (the differentiator) — table: days × issues, hours per cell, daily totals,
  gap highlighting (days under expected hours). `--last` for previous week.
- `ls` — my worklogs for a day/range, with worklog IDs.
- `edit <worklog-id>` / `rm <worklog-id>` — fix own entries.
- `issues` — my assigned/recent issues (key + summary) for copy-paste; plain table.
- README with 60-second setup; published package + GitHub release binaries.

## Explicitly out of scope

- Jira Server / Data Center (auth + API differ).
- OAuth 2.0 (API token only).
- Live start/stop timer.
- Tempo/Toggl/ClickUp integrations.
- Issue creation, transitions, comments — not a Jira client.
- Full-app TUI / fuzzy search across all of Jira (interactive `log` picker over the
  active sprint IS in scope; anything beyond that is v2).
- MCP server / LLM anything.

## Architecture (validated)

- **Stack:** Go — single static binary, trivial install via Homebrew tap + GitHub
  releases (goreleaser), no runtime dependency; user already learning Go.
- **External deps:**
  - Jira Cloud REST API v3 (`/rest/api/3/issue/{key}/worklog`, `/rest/api/3/search`
    with JQL `worklogAuthor = currentUser()`). Failure mode: rate limits (429) and
    the deprecated-field churn Atlassian does; pin to documented v3 fields.
  - Jira Agile REST API 1.0 (`/rest/agile/1.0/board`, `/board/{id}/sprint?state=active`,
    `/sprint/{id}/issue`) for board picker + active-sprint issue list. Failure mode:
    board with no active sprint → interactive `log` falls back to `issues`-style
    assigned list with a notice.
  - `zalando/go-keyring` for credential storage. Failure mode: headless Linux without
    a secret service → fallback to 0600 file with explicit warning.
  - `charmbracelet/bubbletea` + `bubbles` for the interactive picker (issue list +
    date stepper).
- **Data model:** Config (site, email, boardId, boardName, defaults) · Worklog
  (issueKey, started, timeSpentSeconds, comment, id) · Issue (key, summary) ·
  Sprint (id, name, startDate, endDate). No local DB — Jira is the source of truth.

## Build slices

1. **`auth` (incl. board picker) + `week`** — proves the riskiest thing first: that
   the timesheet view is buildable from Jira's API (JQL for issues I logged on +
   per-issue worklog fetch, filtered to me) and that it's genuinely more useful than
   the Jira UI. If this view disappoints, stop here.
2. **`log` with `--date`/`--at` backfill** — the verb, non-interactive path first.
   Backdated `started` verified against a real Jira Cloud site.
3. **Interactive `log`** — active sprint fetch, issue picker, date stepper
   (weekends included, day names shown), duration/comment prompts. Plus `board`
   switch command.
4. **`ls` / `edit` / `rm`** — close the fix-mistakes loop.
5. **`issues`** — convenience lookup.
6. **Package & publish** — goreleaser, Homebrew tap, README, post to r/jira +
   Hacker News "Show HN". Starts the 4-week adoption clock.

## Definition of done (for the MVP, not the product)

Published and installable by a stranger in under a minute; you personally log all
work time with it for two consecutive weeks; the 4-week adoption signal measured and
a promote/shelve decision written back into BRIEF.md.
