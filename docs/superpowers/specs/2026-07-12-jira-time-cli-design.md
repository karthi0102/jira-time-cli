# Jira Time CLI (`jt`) — Design Spec

> Expands `MVP-SPEC.md` (validate-idea Stage 2 output, GO verdict) into the full design.
> Companion implementation plan: `docs/superpowers/plans/2026-07-12-jira-time-cli-mvp.md`.

- **Binary:** `jt`
- **Date:** 2026-07-12
- **Status:** Approved design; implementation not started.

## 1. Problem & positioning

Logging time from the terminal is solved (ankitpokhrel/jira-cli). The unsolved pain is
**"where did my week go"**: a timesheet of *my* worklogs across issues — daily totals,
missing days, quick fixes. Jira's UI buries it; Tempo charges for it.

`jt` is worklog-FIRST: the `week` timesheet is the product, `log` is the verb.
Everything else exists only to serve those two.

## 2. Success criteria (from MVP-SPEC)

- Stranger installs and reaches a working `jt week` in under 60 seconds.
- Author logs all work time with it for two consecutive weeks.
- Within 4 weeks of publishing: ≥25 stranger installs AND ≥3 unsolicited feedback
  events → promote; fewer → shelve. Decision written back into `BRIEF.md`.

## 3. CLI surface

All commands exit 0 on success, 1 on any error (message on stderr prefixed `error:`).
Tables go to stdout (pipe-friendly); prompts and progress go to stderr.

### 3.1 `jt auth`

Interactive setup. Prompts in order: site URL, email, API token (with link to
Atlassian token page). Then:

1. Verifies credentials via `GET /rest/api/3/myself`; prints `✓ Authenticated as <name>`.
2. Stores token (see §7), saves config (site, email, expectedHours=8).
3. Fetches all boards, shows a numbered list `1) PAY board (scrum)`, reads a number,
   saves `boardId` + `boardName`.

Re-running `auth` overwrites everything — it is also the "reconnect" story.

### 3.2 `jt board`

Prints current board, then re-runs the same numbered picker and persists the choice.
Exists because users belong to multiple boards and the active sprint is per-board.

### 3.3 `jt log ISSUE-KEY DURATION [COMMENT]` (fast path)

- `DURATION`: `2h`, `1h30m`, `90m`, `0.5h` (see §5 grammar).
- `--date today|yesterday|YYYY-MM-DD` (default today).
- `--at HH:MM` start time. Default: current time when logging today, `09:00` when
  backdating (a backdated "now" timestamp is a lie twice over).
- Output: `✓ Logged 1h 30m on PAY-101 (Sat 2026-07-11) [worklog 10023]`.

### 3.4 `jt log` (no args — interactive, sprint-aware)

Four-step flow; esc/ctrl+c anywhere aborts with nothing written:

1. **Context header:** `Sprint: <name> (<start> – <end>) · board <boardName>` from the
   configured board's active sprint. If the board has no active sprint (or is kanban →
   Agile API errors on /sprint): print notice `No active sprint on board — showing
   your open issues instead.` and use JQL `assignee = currentUser() AND statusCategory
   != Done ORDER BY updated DESC`.
2. **Issue picker:** full-screen-free list, `❯` cursor, ↑/↓ (and j/k), enter selects.
   Line format: `KEY          summary`.
3. **Date stepper:** `Date: ◀ Sat 2026-07-11 ▶` — starts at today; ←/→ (and h/l) steps
   exactly one day; **Saturday and Sunday are steppable, never skipped**; the day name
   is always rendered (`Mon 2006-01-02` format). Enter confirms.
4. **Prompts:** duration (re-prompts until parseable), optional comment (empty = none).

Then writes the worklog exactly like the fast path and prints the same confirmation.
Selections echo to the transcript (`Issue: …`, `Date: …`) so the session is auditable
after the TUI clears.

### 3.5 `jt week` — the differentiator

Days × issues table for the current Mon–Sun week; `--last` for the previous week.

```
Week Mon 2026-07-06 – Sun 2026-07-12

Issue                      Mon 07-06  Tue 07-07  Wed 07-08  ...  Sat 07-11  Sun 07-12  Total
PAY-101 Fix webhook retry  2.0        ·          1.5             ·          ·          3.5
PAY-105 Refund validation  ·          6.0        ·               1.0        ·          7.0
Total                      2.0        6.0 !      1.5 !           1.0        ·          10.5

! = weekday under 8h target
```

- Cells: hours with one decimal; `·` for zero (visual scanning beats `0.0` noise).
- Rows sorted by issue key; summaries truncated at 30 chars.
- **Gap highlighting:** `!` on Mon–Fri day totals below `expectedHours` (config,
  default 8). Weekend totals never get the marker — weekend logging is possible, not
  expected.
- Week runs Monday–Sunday, computed in local time.

### 3.6 `jt ls`

My worklogs with the IDs needed for `edit`/`rm`. `--date` (default today) or
`--from`/`--to` range; if both are given, `--from`/`--to` wins. Columns: `Date · Time · Issue · Spent · Worklog ID · Comment`,
sorted chronologically, with a total line.

### 3.7 `jt edit ISSUE-KEY WORKLOG-ID` / `jt rm ISSUE-KEY WORKLOG-ID`

- `edit` flags: `--time`, `--comment`, `--date`, `--at` — only provided fields change;
  no flags → error listing the options.
- `rm` confirms `[y/N]` unless `--yes/-y`.
- **Deviation from MVP-SPEC** (which said `edit <worklog-id>` only): Jira's API
  addresses worklogs as `/issue/{key}/worklog/{id}`, so both are required. `ls`
  prints both columns adjacent for copy-paste.

### 3.8 `jt issues`

My open issues (`assignee = currentUser() AND statusCategory != Done ORDER BY updated
DESC`) as a plain `KEY  summary` table. Copy-paste fodder for the fast path.

## 4. Architecture

```
cmd/        cobra commands — thin: parse flags, call internal, format output
internal/
  duration/   pure: "1h30m" ↔ seconds
  dates/      pure: resolve today/yesterday/ISO, Mon–Sun week bounds, "Sat 2026-07-11" labels
  config/     ~/.config/jt/config.json (0600)
  secret/     API token: OS keychain, else 0600 file + stderr warning
  jira/       HTTP client + typed endpoints (v3 REST + Agile 1.0)
  timesheet/  pure: worklogs → days×issues Grid; Grid → table text
  ui/         bubbletea issue picker + date stepper; validated stdin prompts
```

Rules:

- Dependency direction only downward: `cmd → internal/*`; `timesheet`/`ui` may import
  `jira` types + `dates`/`duration`; nothing imports `cmd`.
- All logic lives in `internal/` with unit tests; `cmd/` is glue verified manually.
- No Jira SDK — stdlib `net/http` against pinned, documented endpoints only.
- No local DB, no cache: Jira is the source of truth; every command fetches live.

## 5. Domain rules

**Duration grammar** — `^(\d+(\.\d+)?h)?(\d+m)?$`, at least one part, result > 0.
Accepted: `2h`, `1h30m`, `90m`, `0.5h`, `45m`. Rejected: `2h30` (ambiguous), `0h`,
negatives, `1.5h30m` is accepted by grammar but silly-harmless. Display formatting is
the inverse: `7200 → "2h"`, `5400 → "1h 30m"`, `2700 → "45m"`.

**Dates** — `today`, `yesterday`, `YYYY-MM-DD`, all local time. Week = Monday 00:00
local through Sunday. Day labels always include the weekday name.

**Timesheet aggregation** — a worklog belongs to the local calendar day of its
`started` timestamp. Multiple worklogs on the same issue+day sum into one cell.
Worklogs outside the requested week are dropped, not clamped.

**"My" worklogs** — two-step: JQL `worklogAuthor = currentUser() AND worklogDate >=
<from> AND worklogDate <= <to>` finds candidate issues; then each issue's full worklog
list is fetched and filtered client-side to `author.accountId == myself.accountId`
within the range (issue worklog lists include everyone's entries; JQL alone can't
filter the entries themselves).

## 6. Jira API contract

| Purpose | Endpoint | Notes |
|---|---|---|
| Verify auth / accountId | `GET /rest/api/3/myself` | run at auth + before week/ls |
| Find issues by JQL | `GET /rest/api/3/search/jql` | enhanced search; `nextPageToken` pagination; `fields=summary`, `maxResults=100` |
| Worklog CRUD | `GET/POST /rest/api/3/issue/{key}/worklog`, `PUT/DELETE …/worklog/{id}` | list paginates via `startAt`/`total` |
| Boards | `GET /rest/agile/1.0/board` | paginates via `isLast` |
| Active sprint | `GET /rest/agile/1.0/board/{id}/sprint?state=active` | empty `values` → no sprint (nil, not error); 400 on kanban boards → treated as no sprint |
| Sprint issues | `GET /rest/agile/1.0/sprint/{id}/issue` | `fields=summary`, `startAt` pagination |

- **Auth:** HTTP basic, `email:api-token`, every request.
- **Timestamps:** worklog `started` uses Jira's exact layout
  `2006-01-02T15:04:05.000-0700` — both written and parsed.
- **Comments:** REST v3 requires ADF. Write: one `doc → paragraph → text` node. Read:
  recursive plain-text extraction of `text` nodes (foreign formatting degrades to its
  text content, never errors).
- **Rate limits / flakiness:** 429 and 5xx retried up to 3× with exponential backoff
  (1s/2s/4s), honoring `Retry-After`. 401 gets a targeted message: re-run `jt auth`.
  Other non-2xx surface status + response body.
- Only documented fields are mapped into structs — Atlassian churns the rest.

## 7. Config & credentials

- **Config:** `~/.config/jt/config.json` (`os.UserConfigDir`), mode 0600, dir 0700.
  Fields: `site`, `email`, `board_id`, `board_name`, `expected_hours` (default 8).
  Missing file → every command errors with "run `jt auth` first".
- **Token:** never in config. OS keychain via `zalando/go-keyring`, service
  `jt-jira-time-cli`, key `site|email`. Keychain unavailable (headless Linux) →
  `~/.config/jt/token`, mode 0600, loud stderr warning. Reads try keychain first,
  then file.

## 8. Error handling summary

| Failure | Behavior |
|---|---|
| No config / no token | "run `jt auth` first" |
| Bad credentials (401) | targeted re-auth hint |
| 429 / 5xx | 3 retries w/ backoff, then surface |
| No boards visible | auth fails with explicit message |
| No active sprint / kanban board | interactive log falls back to assigned-issues list + notice |
| Empty sprint | same fallback |
| Unparseable duration in prompt | inline error, re-prompt (never crash) |
| esc/ctrl+c in any picker | abort, nothing written |
| Bad date/time flag | error naming accepted formats |

## 9. Testing strategy

- **Unit (TDD):** `duration`, `dates`, `config`, `timesheet` — pure, table-driven.
- **API (TDD):** `jira` against `net/http/httptest` fakes asserting paths, auth
  headers, pagination, retry behavior, and exact wire formats (`started` layout, ADF
  shape).
- **Manual against real Jira Cloud** (spec-mandated): auth + board list, `week`
  correctness, backdated `log --date --at` visible in Jira UI at the right time,
  interactive flow (weekend stepping, day names, abort), full ls→edit→rm loop.
- `ui` bubbletea models and `cmd` glue carry no unit tests — kept trivially thin;
  covered by the manual pass.

## 10. Distribution

goreleaser: darwin/linux/windows × amd64/arm64, CGO disabled. Homebrew tap
(`brew install <user>/tap/jt`) + GitHub release archives. README leads with the
`week` table, then 60-second setup. Publishing starts the 4-week adoption clock.

## 11. Decisions log

| Decision | Choice | Why |
|---|---|---|
| Language | Go | static binary, brew-friendly, author learning Go (validated in MVP-SPEC) |
| Sprint discovery | Agile API w/ stored boardId (not `openSprints()` JQL) | exact sprint name/dates for header; board picker already needed |
| Board selection | at `auth`, switchable via `board` | active sprint is per-board; users have several |
| `edit`/`rm` args | `ISSUE-KEY WORKLOG-ID` | API requires the issue; deviation from MVP-SPEC noted §3.7 |
| Backdated `--at` default | 09:00 | current clock time on a past day is misleading |
| Weekend handling | steppable in picker, shown in week, never gap-marked | user logs weekends sometimes; targets apply Mon–Fri |
| TUI scope | picker + stepper only, no full-app TUI | MVP-SPEC out-of-scope line; plain output first |
| Interactive lib | bubbletea + lipgloss (no `huh`) | date stepper needs custom key handling anyway |
| Search endpoint | `/rest/api/3/search/jql` | old `/search` deprecated by Atlassian |

## 12. Out of scope (unchanged from MVP-SPEC)

Jira Server/DC · OAuth · live timers · Tempo/Toggl/ClickUp · issue
creation/transitions/comments · full-Jira fuzzy TUI · MCP/LLM anything.
