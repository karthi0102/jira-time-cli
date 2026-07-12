# Brief: Jira Time CLI

> Stage 1 artifact. Written during the shaping conversation, before any code.
> The validate-idea skill reads this file.

- **Slug:** `jira-time-cli`
- **Date:** 2026-07-11
- **Status:** VALIDATED  <!-- GO 2026-07-11, repositioned worklog-first/timesheet — see MVP-SPEC.md -->

## Problem
Logging time in Jira's web UI is slow and disruptive: open browser, find the issue,
open the worklog dialog, fill fields, repeat several times a day. Developers who live
in the terminal context-switch out of their flow just to record "2h on TIME-123".
Existing options don't fit: Tempo is a paid add-on, generic Jira CLIs treat worklogs
as an afterthought, and MCP-based approaches require an LLM session just to log time.
The Jira Cloud REST API (`POST /rest/api/3/issue/{key}/worklog`) supports this
directly — a thin, fast CLI is all that's missing.

## Who it's for
Developers on Jira Cloud who work primarily in the terminal and must log time daily
(agencies, consultancies, teams with mandatory worklogs). Distributed as a public
package so anyone can `install` and use it in under a minute.

## Smallest testable version
A CLI with three commands against Jira Cloud:
1. `auth` — one-time setup: site URL + email + API token, stored in the OS keychain.
2. `log <ISSUE-KEY> <duration> [comment]` — create a worklog (e.g. `log TIME-123 2h "code review"`).
3. `issues` — list my assigned/recent issues so the user can pick instead of typing keys.
4. `worklogs [--week]` — view my logged time for today/this week, with edit/delete of own entries.

Ship to one package registry. Success probe: strangers install it and log real time
without reading more than the README.

## Riskiest assumption
That enough terminal-dwelling developers are *forced* to log time in Jira (without
Tempo or another paid tracker already mandated by their org) that a standalone free
CLI gets adopted. If time logging is rare, optional, or already owned by Tempo/Toggl
integrations at most shops, the audience collapses to a handful of users.

## Rough architecture
- Single-binary or single-install CLI (language TBD: Go for static binary + Homebrew,
  or Node/TypeScript for npm reach — decide in validation).
- Jira Cloud REST API v3 directly over HTTPS; Basic auth header (email + API token).
- Credentials in OS keychain (macOS Keychain / libsecret / Windows Credential Manager),
  never plaintext config.
- Local config file for site URL + defaults; no server, no database, no telemetry.
- Duration parser (`2h`, `1h 30m`, `90m`) → Jira `timeSpentSeconds`.

## Non-goals
- No Jira Server / Data Center support in v1 (different auth + API version).
- No OAuth 2.0 flow (API token only; no app registration, no token refresh).
- No live start/stop timer in v1 — log after the fact only.
- No Tempo API integration.
- No MCP server or LLM involvement — plain deterministic CLI.
- No issue creation/transitions/comments — this is a worklog tool, not a Jira client.

## Open questions
- Language/distribution: Go + Homebrew/GitHub releases vs TypeScript + npm — which
  reaches the target user with less friction?
- Interactive picker (fuzzy-find issue list) in v1, or plain table output first?
- Does Jira Cloud's worklog API honor `started` timestamps cleanly for backdated
  logs (yesterday's forgotten hours)? Verify during validation.
- Name availability on the chosen registry (`jlog`? `jt`? check collisions).
