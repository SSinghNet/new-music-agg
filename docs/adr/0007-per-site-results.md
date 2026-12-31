# 7. Report scrape results per site

## Status

Accepted. Recorded 2026-12-27. Size, entry and address limits added 2026-12-31.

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

XXL listings do not always contain a "Songs" or "Projects" roundup. When the listings had entries but no roundups, XXL has no error.

The job status and the existing fields keep their meaning. A job is still `completed` if anything was published. The `started` message has no `sources`.

Each scraper gets a `Site` from `internal/scraper/site.go`, which records its failures. HTML fetches fail on any final status other than 200 and on responses that are not HTML.

## Consequences

- Consumers must read `sources` to see trouble with one site. `status` alone does not show it.
- An entry that is fetched but does not parse is only logged. A layout change shows up as `no releases found` only when the whole site yields nothing.
- When a shutdown interrupts a job, `sources` holds the failures recorded so far. `no releases found` is not reported, because the sites may not have finished.
