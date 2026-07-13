# jt meetings — Google Calendar → Jira worklog sync

**Date:** 2026-07-13
**Status:** Approved

## Purpose

Log meeting time to Jira automatically. Pull the day's Google Calendar events, map each
meeting to a sprint ticket by configurable title rules, and log worklogs through the
existing `jt` worklog path — one confirmation for the whole day.

## Problem

Meeting time must be logged against sprint tickets, but ticket IDs change every sprint
(e.g. each sprint gets a fresh "Sprint Ceremonies" ticket). Different meetings belong on
different tickets. Manual lookup + logging per meeting is tedious and error-prone.

What *is* stable across sprints: ticket **summary naming** (e.g. "Sprint Ceremonies",
"Meetings"). Mapping therefore targets summary patterns, never ticket IDs.

## Approach

Shell out to the `gws` CLI (Google Workspace CLI, already installed and authenticated)
as a subprocess for calendar access. No Google OAuth or API client inside `jt`.

Rejected alternatives:
- **Native Go Google Calendar client** — requires OAuth consent app, token storage,
  refresh handling; duplicates what gws already does. Revisit only if gws becomes a
  problem; the calendar-fetch step is isolated behind one function so a swap is cheap.
- **Manual export / MCP paste** — no automation, defeats the purpose.

## Components

### 1. Mapping config — `~/.config/jt/meetings.json`

```json
{
  "rules": [
    { "match": "standup|retro|planning|refinement", "ticket": "Sprint Ceremonies" },
    { "match": "1:1|one on one",                    "ticket": "Meetings" },
    { "match": ".*",                                "ticket": "Meetings" }
  ],
  "round_to_minutes": 15,
  "skip_declined": true
}
```

- `rules[].match` — case-insensitive regex tested against the meeting title. First
  matching rule wins, so order matters; a `.*` catch-all may sit last (optional).
- `rules[].ticket` — case-insensitive **substring pattern on ticket summary**, resolved
  against current sprint issues at runtime (reuses the existing sprint issue cache from
  `jt ls`). New sprint → same pattern resolves to the new ticket ID automatically.
- Pattern matches 0 sprint tickets → meeting listed as **unmatched** (skipped, visible).
- Pattern matches >1 → shortest summary wins; warning printed.
- `round_to_minutes` — round each meeting duration up to this granularity (default 15).
- `skip_declined` — drop events the user declined (default true).

New package: `internal/meetings` — config load/save, rule matching, ticket resolution.

### 2. Calendar fetch — `internal/gcal`

Runs `gws calendar events list` with the day's time bounds
(`timeMin`/`timeMax`, `singleEvents=true`, `orderBy=startTime`), parses JSON from stdout.

Filters applied after fetch:
- declined events (own `responseStatus == "declined"`, when `skip_declined`)
- all-day events (no `dateTime` on start)
- zero-duration events

If the `gws` binary is missing or exits non-zero: fail fast with a clear message
("gws CLI required — see README") — no partial behavior.

### 3. Command — `cmd/meetings.go`

```
jt meetings [today|yesterday|YYYY-MM-DD]   # default: today
jt meetings init                            # write starter meetings.json, print today's
                                            # meetings + sprint tickets to help author rules
```

Flow:
1. Resolve date (existing `internal/dates`).
2. Fetch + filter calendar events.
3. Load rules; match each meeting → ticket pattern → sprint ticket (via sprint cache;
   `--refresh` flag forces cache refresh, same as `jt ls`).
4. **Dedup:** skip a meeting if a worklog already exists on the target ticket, same day,
   with comment equal to the meeting title.
5. Print review table: `TIME  MEETING  → TICKET  DUR  STATUS` where status is one of
   `ok` / `unmatched` / `already logged`. Colored via existing `internal/ui` styles.
6. Single y/N confirm → log all `ok` rows through the existing worklog code path,
   worklog comment = meeting title, start time = event start.
7. Print updated day total using the existing LoggedChip.

Nothing is written to Jira before the confirm. `n` aborts cleanly.

### 4. Dedup strategy

Dedup key = (target ticket, date, comment == meeting title). Stateless — derived from
Jira worklogs themselves, so it survives cache wipes and works across machines. Two
distinct same-titled meetings on one day collide (second is skipped as already logged);
accepted as a rare edge case.

## Error handling

- gws missing / auth expired → single clear error, exit 1.
- Invalid regex in a rule → error naming the bad rule at config load.
- No meetings after filtering → "no meetings to log", exit 0.
- Jira worklog POST failure mid-batch → report which entries succeeded/failed; already-
  logged entries are protected by dedup on re-run, so re-running is safe.

## Testing

- `internal/meetings`: rule matching (first-wins, case-insensitivity, catch-all,
  invalid regex), ticket pattern resolution (0/1/many matches, shortest-wins).
- `internal/gcal`: JSON parsing + filters from canned gws output fixtures; gws invocation
  behind an exec seam so tests never call the real binary.
- Dedup: worklog-comparison logic against fixture worklogs.
- Command-level flow covered by the existing httptest-based Jira client test style.

## Out of scope (YAGNI)

- Editing durations/tickets inside the review table (change config or use `jt log`).
- Multi-calendar support (primary calendar only).
- Native Google API client.
- Auto-run / scheduling.
