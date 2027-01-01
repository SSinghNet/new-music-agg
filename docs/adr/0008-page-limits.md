# 8. Default to one page and limit concurrent pages

## Status

Accepted. Recorded 2026-12-27. The Needle Drop changed 2027-01-01.

## Context

`POST /scrape` without `pages` scraped 50 pages. One page is roughly 280 releases, and each release takes about 13 seconds to import because of MusicBrainz limits.

A run with many pages also started every page of every site at the same instant.

## Decision

- `pages` defaults to 1. The maximum stays 50.
- `Run` in `internal/scraper/scraper.go` fetches at most 4 pages of a site at once. Pitchfork albums and tracks share that limit.

## Consequences

- Scraping further back needs an explicit `pages` value. With `pages=1` The Needle Drop gives the newest 15 reviews, from its feed. With more it makes about 11 requests for each page, one at a time, so a job with many pages takes minutes. See ADR 5.
- One page takes about an hour to import.
- After a shutdown starts, pages still waiting for a slot are not fetched.
