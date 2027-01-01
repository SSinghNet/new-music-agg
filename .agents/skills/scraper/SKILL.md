---
name: scraper
description: Add a new release source or repair a broken scraper in internal/scraper. Use when a site stops returning releases, a live scraper test fails, its markup or feed changes, or a new music site needs scraping.
---

# Add or repair a scraper

## Find out what the site returns

1. For a repair, run the failing test alone, for example `go test ./internal/scraper -run TestGetAlbums$ -v`. Read the log lines, which include text that failed to parse.
2. Fetch the live page or feed and check the selectors or fields against that response. Never guess selectors or rely on memory of the site.
3. If the site blocks the request or is down, report that. Do not change the parser.

## Make the change

For a repair, change only that site's file. For a new site:

1. Add a `SourceName` constant in `internal/models/release.go`, and its host to `siteHosts` in `internal/scraper/site.go`. Requests to other hosts are refused.
2. Add `internal/scraper/<site>.go` with an exported `Get...` function that takes a `*Site` and returns `[]*models.Release`, and a `make<Site>Release` helper. The helper returns nil when the name, artists or date is unusable.
3. Log bad input with the site name as a prefix and skip it. One bad entry must not lose the rest.
   Collapse whitespace in names and artists with `collapseSpace`, because `Release.Key()` does not. `onlyText` already does.
   Read titles with `onlyText`, not `ChildText`, which joins every match into one string. `onlyText` skips entries with several titles.
4. Use `site.get` for plain HTTP, or `newHTMLCollector` with `site.visit` for HTML. Build links with `linkOn`, and stop at `site.overEntryLimit`. Report other fetch or decode errors with `site.fetchFailed`, so they are logged and counted in the job's `sources`. See `docs/adr/0007-per-site-results.md`.
5. Register it in `Run` in `scraper.go`: create its `Site`, add it to `sites` and launch it. Use the per-page loop if the site is fetched one page at a time, or a single `launch` if it handles paging itself.

## Test

1. Add a live test that passes the result to `checkReleases`.
2. If parsing is more than selectors, put it in a function that takes a string and test it offline. Name the test `TestParse...`, never `TestGet...`, and use text copied from the real site. `TestParseNPRDescription` is an example.
3. Add the site to `allSources` and `workingSites` in `run_test.go`.
4. Run the offline tests, the site's live test and `go vet ./...`.

## Site notes

- Pitchfork, Bandcamp and XXL pages start at 1.
- XXL results are selected by the offset in the URL, not the page number. The site returns 10 entries for page 1 and 12 for each later page, so the offsets are 0, 10, 22 and so on.
- XXL stopped its weekly roundups in September 2025. `no roundups found` is normal for a few pages, and `TestGetBangers` accepts it, but not a listing without readable entries. New entries push the old roundups further back, so `TestGetOldBangersRoundups` opens two of them by their address.
- Stereogum follows next-page links up to the page limit. Artist text with a separator is split using the article's tags. See `docs/adr/0006-band-names-with-separators.md`.
- NPR, XXL, Bandcamp and Pitchfork have no artist tags, so band names are kept whole by rules. See `docs/adr/0006-band-names-with-separators.md`.
- NPR descriptions list albums as `Artist, 'Title'`, as an unquoted `Artist, Title` bullet, as a bullet with a colon or a space before the quoted title, with the title on the line after a timestamped artist, on the line after `Album No. 1`, or as a bold artist and an italic title. Text after the closing quote is ignored. See `docs/adr/0004-npr-podcast-feed.md`.
- The Needle Drop titles are `Artist - Title`, or `TND Staff Album Review: 'Title' by Artist`. Other titles, such as `Artist's Title is NOT GOOD`, are logged and skipped. Joint artists are split using the post's tags. See `docs/adr/0005-needle-drop-artist-tags.md`.
- The Needle Drop is read from the feed of its album reviews, which has only the newest 15. With more than one page, listing pages and single review pages are read too, one at a time with a pause. The live test reads only the feed. Check the selectors for listing and review pages by hand with a few requests.
