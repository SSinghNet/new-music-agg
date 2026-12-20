# 4. Read NPR releases from the podcast feed

## Status

Accepted. Recorded 2026-12-20 from commit 1741fa2.

## Context

NPR blocks the spoofed browser user agent the scraper used, and no longer marks up albums in the lists it parsed. The New Music Friday podcast feed lists the same albums in its episode descriptions.

## Decision

`internal/scraper/npr.go` reads the podcast feed and parses albums from the episode descriptions.

## Consequences

- Descriptions come in several text formats, which `TestParseNPRDescription` covers.
- The feed holds roughly two years of New Music Friday episodes, which limits how far back a scrape can go.
