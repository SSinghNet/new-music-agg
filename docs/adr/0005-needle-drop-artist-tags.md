# 5. Split Needle Drop artists using post tags

## Status

Accepted. Recorded 2026-12-20. Reading the feed added 2026-12-31.

## Context

Needle Drop review titles join collaborators with `&`, `x`, `,` or `with`. Band names use the same separators, such as "King Gizzard & The Lizard Wizard" and "Tyler, the Creator". The title alone cannot tell them apart. Each post also has tags, which usually include one for each artist.

At the end of December 2026 the site was redesigned. Its listing pages no longer show tags or publish dates. The feed of the album reviews, `https://theneedledrop.com/album-reviews/rss/`, has the title, link, publish date and tags of each review. Fetching each review page would also give them, but needs about 11 requests for each listing page instead of 1.

On 2026-12-31 the feed held the newest 15 reviews, from 2026-11-06 to 2026-12-22. It names no older pages.

## Decision

`internal/scraper/needledrop.go` splits the artist text only when every part matches a tag on the post. Otherwise it keeps the text as one artist.

The reviews and their tags come from the feed, which is read once for each job, whatever `pages` is. Entries without the tag "Album Reviews" are logged and skipped. The feed's times are converted to New York time before taking the date, because that gives the dates the listing showed.

## Consequences

- Collaborators stay joined when a tag is missing or misspelled.
- Reviews older than the feed cannot be scraped. If no job runs while 15 new reviews come out, some are missed.
- Artists are part of `Release.Key()`, so a tag edited after a scrape can change a release's ID.
