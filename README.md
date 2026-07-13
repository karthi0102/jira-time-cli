# jt — worklog-first Jira time tracking

`jt` is a CLI for logging and reviewing Jira Cloud worklogs without leaving
the terminal. Built around one question: **where did my day/week go?**

## Install

### Right now: `go install`

Requires Go 1.26+.

```
go install github.com/karthi/jira-time-cli@latest
```

This puts the `jt` binary at `$(go env GOPATH)/bin/jt` — make sure that's on
your `PATH`.

### Build from source

```
git clone https://github.com/karthi/jira-time-cli.git
cd jira-time-cli
go build -o jt .
sudo mv jt /usr/local/bin/   # or anywhere on your PATH
```

### Homebrew / apt — not yet, here's the path to get there

Neither is live yet — this repo hasn't cut a release. `.goreleaser.yaml` in
this repo is already set up to produce both once you're ready:

- **Homebrew**: `goreleaser release` (on a pushed git tag, with
  `GITHUB_TOKEN` set) builds binaries and pushes a formula to a
  `homebrew-tap` repo. After that, install is:
  ```
  brew tap karthi0102/tap
  brew install jt
  ```
- **apt/.deb**: the same `goreleaser release` also produces a `.deb` via
  `nfpm`, attached to the GitHub release. Real `apt install` needs a hosted
  apt repository (e.g. `packagecloud.io`, or a self-hosted repo on GitHub
  Pages) — out of scope until this project needs wider distribution. Until
  then, download the `.deb` from the release and:
  ```
  sudo dpkg -i jt_<version>_linux_amd64.deb
  ```

To cut a release yourself: tag (`git tag v0.1.0 && git push --tags`), then
`goreleaser release` with `GITHUB_TOKEN` exported.

## Setup

```
jt auth
```

Prompts for your Jira site URL, email, and an [API
token](https://id.atlassian.com/manage-profile/security/api-tokens), verifies
them, stores the token in your OS keychain (falls back to a `0600` file if no
keychain is available), then lets you pick your board.

Config lives at `~/.config/jt/config.json` (site, email, board, per-day
expected-hours target — never the token). Cache lives alongside it at
`~/.config/jt/cache/`.

## Commands

| Command | What it does |
|---|---|
| `jt log` | Interactive: pick a date → see the day's logged-so-far total → pick a sprint ticket (colored by type) → duration + comment → post. Loops back to let you log another ticket for the same day. |
| `jt log KEY DURATION [COMMENT]` | Fast path, no prompts. `jt log FLAS-123 1h30m "code review"` |
| `jt ls` | Your current sprint's tickets (mine + unassigned), with board/sprint/today's-logged header. |
| `jt worklogs [--date/--from/--to]` | Your logged worklogs for a day or range, with worklog IDs (for `edit`/`rm`). |
| `jt week [--last]` | Timesheet grid: days × issues, with a `!` marker on weekdays under your expected-hours target. |
| `jt edit KEY WORKLOG-ID [--time/--comment/--date/--at]` | Edit an existing worklog. |
| `jt rm KEY WORKLOG-ID [--yes]` | Delete a worklog. |
| `jt board` | Show/switch the configured board. |
| `jt auth` | (Re-)connect to Jira and pick a board. |
| `jt meetings [today\|yesterday\|YYYY-MM-DD]` | Match the day's Google Calendar meetings to sprint tickets and log them in one confirm. |
| `jt meetings init` | Write a starter `meetings.json` and print today's meetings + current sprint tickets to help write rules. |

Date flags accept `today`, `yesterday`, or `YYYY-MM-DD`. Backdated entries
default to a 09:00 start unless `--at HH:MM` is given.

## Meeting → ticket sync (`jt meetings`)

Logs meeting time straight from your Google Calendar, without looking up ticket
IDs by hand.

**Requires:** the `gws` (Google Workspace CLI) binary installed and
authenticated (`gws calendar events list ...` must work) — `jt` never talks
to Google directly, it shells out to `gws` for calendar access.

**Setup:**

```
jt meetings init
```

Writes `~/.config/jt/meetings.json` and prints your current sprint tickets and
today's meetings, so you can see what to write rules against.

**Config format** (`~/.config/jt/meetings.json`):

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

- `match` — case-insensitive regex tested against the meeting title. First
  matching rule wins, so order matters.
- `ticket` — case-insensitive **substring of a sprint ticket's summary**, not
  a ticket key. Resolved against the current sprint at runtime (same cache as
  `jt ls`), so the pattern keeps working after the ticket ID changes next
  sprint. If a pattern matches several tickets, the one with the shortest
  summary wins (and a warning is printed).
- `round_to_minutes` — round each meeting's duration up to this granularity
  (0 disables rounding; edit the file directly to set it, since `jt meetings
  init` always writes a positive default).
- `skip_declined` — drop meetings you declined (same caveat: edit the file
  directly to set this to `false`).

**Usage:**

```
jt meetings            # today
jt meetings yesterday
jt meetings 2026-07-10
jt meetings --refresh   # bypass the sprint ticket cache
```

Prints a review table (time, meeting, matched ticket, duration, status —
`ok` / `unmatched` / `already logged`), then a single `y/N` confirm logs every
`ok` row as a worklog with the meeting title as the comment. Meetings with no
matching rule or no matching sprint ticket show as `unmatched` and are
skipped — nothing partial gets logged. A meeting is `already logged` (and
skipped) if a worklog with that exact title already exists on the same ticket
that day, so re-running `jt meetings` is always safe.

## Sprint ticket caching

`jt ls` and interactive `jt log` cache the sprint's ticket list — it only
changes when the sprint itself changes, so the cache never expires on its
own. Pass `--refresh`/`-r` to force a live pull (e.g. after a ticket's been
added to or removed from the sprint):

```
jt ls --refresh
jt log --refresh
```

## Colors

Ticket types are color-tagged (Task, Story, Bug, Time Off/Leave, other), and
logged-time totals are highlighted green (met your `expected_hours` target)
or red (short) — see `internal/ui/style.go` to adjust the palette. Colors
auto-disable when output isn't a terminal (piping, redirecting to a file).

## Development

```
go test ./...      # unit tests
go build -o jt .    # build
```

Tests cover duration/date parsing, the file cache, timesheet aggregation,
issue-type/color mapping, and the Jira HTTP client (retries, pagination,
auth) against a mocked server — no live Jira credentials needed to run them.
