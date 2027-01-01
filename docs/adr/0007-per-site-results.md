# 7. Report scrape results per site

## Status

Accepted. Recorded 2026-12-27. Size, entry and address limits added 2026-12-31. `no roundups found` and the early stop added 2027-01-01.

## Context

An audit found that a job reported "completed, errors=0" while Pitchfork and The Needle Drop were unreachable. Fetch errors only went to the log, and `errors` counts failed Kafka deliveries.

## Decision

The final message on `scrape-jobs` has a `sources` array with one entry for each of the six sites, including sites without trouble:

- `source`: the `SourceName` value.
- `published`: releases of that site delivered to Kafka.
- `failed_fetches`: pages, feeds and articles that could not be fetched or decoded after retries. A panic in a scraper goroutine also counts. So does:
  - an HTML page over 4 MB, which is not parsed, because the parsed tree of a large page can use up the container's memory. The largest real page seen was 2.1 MB.
  - a page, article or episode with more than 200 entries. The first 200 are kept. The largest real page seen had 96.
  - an address or redirect that is not HTTPS on the site's own host, with or without `www.`.
- `error`: the first failure, shortened to printable text. It is `no releases found` when nothing failed but the site yielded no releases, and absent when there was no trouble.

If The Needle Drop stopped early, as described in ADR 5, `error` starts with that, and the first failure comes after it: `stopped on page 2 after 5 failures in a row, 9 of 10 pages not fully read; first failure: ...`. If the last page is known, only the pages up to it count.

XXL listings do not always contain a "Songs" or "Projects" roundup. When the listings had entries with a title, link and date, but no roundups, and nothing failed, the error is `no roundups found`.

Until 2027-01-01 such a job had no error. XXL published its weekly roundups until 2025-09-05. On 2026-12-31, 46 of the newest 48 entries were read and none was a newer roundup. So a job with `pages=1` finds nothing from XXL and did not say so. The owner keeps XXL, because old roundups are to be imported from every source once the site is published.

The job status and the existing fields keep their meaning. A job is still `completed` if anything was published. The `started` message has no `sources`.

Each scraper gets a `Site` from `internal/scraper/site.go`, which records its failures. HTML fetches fail on any final status other than 200 and on responses that are not HTML.

## Consequences

- Consumers must read `sources` to see trouble with one site. `status` alone does not show it.
- `no roundups found` is expected from XXL in every job that does not reach its old roundups. At the end of 2026 those began on page 4. It does not change the job's status.
- An entry that is fetched but does not parse is only logged. A layout change shows up as `no releases found` only when the whole site yields nothing.
- When a shutdown interrupts a job, `sources` holds the failures recorded so far. `no releases found` is not reported, because the sites may not have finished.
