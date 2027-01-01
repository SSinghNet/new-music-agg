# 5. Split Needle Drop artists using post tags

## Status

Accepted. Recorded 2026-12-20. Reading the feed added 2026-12-31. Reading review pages for more than one page added 2027-01-01.

## Context

Needle Drop review titles join collaborators with `&`, `x`, `,` or `with`. Band names use the same separators, such as "King Gizzard & The Lizard Wizard" and "Tyler, the Creator". The title alone cannot tell them apart. Each post also has tags, which usually include one for each artist.

At the end of December 2026 the site was redesigned. Its listing pages no longer show tags or publish dates. The feed of the album reviews, `https://theneedledrop.com/album-reviews/rss/`, has the title, link, publish date and tags of each review. Fetching each review page would also give them, but needs about 11 requests for each listing page instead of 1.

On 2026-12-31 the feed held the newest 15 reviews, from 2026-11-06 to 2026-12-22. It names no older pages.

The owner wants to import old reviews once the site is published, and agreed on 2027-01-01 to open review pages one by one for that, but only when more than one page is asked for. A review page has the title, publish time and tags in its `meta` elements.

## Decision

`internal/scraper/needledrop.go` splits the artist text only when every part matches a tag on the post. Otherwise it keeps the text as one artist.

The reviews and their tags come from the feed, which is read once for each job. With `pages=1` nothing else is read.

With more, the listing pages are read too, and then each listed review that the feed does not have. These requests are made one at a time, with 1 second between an answer and the next request. Each is tried twice. A page that still fails is counted in `failed_fetches` and the others are kept. After 5 failed pages in a row the scraper stops, so that it does not send hundreds of requests to a site that is down or refuses them. The result of the job then says so, see ADR 7. It also stops after the last listing page.

Entries without the tag "Album Reviews" are logged and skipped. Publish times are converted to New York time before taking the date, because that gives the dates the listing showed.

## Consequences

- Collaborators stay joined when a tag is missing or misspelled.
- A listing page has 10 reviews. A job with 10 pages makes about 96 requests and takes about 2 and a half minutes. One with 50 pages makes about 536 and takes about 12 to 16 minutes, at the 0.4 to 0.8 seconds an answer took on 2027-01-01. Page 50 then listed albums that came out in about July 2024.
- Another job cannot start during that time, so a daily job that falls into it is refused.
- Reviews are published as they are read. A shutdown stops the pause at once and loses at most the page being read, so the limits of ADR 2 stay the same. The job does not continue after a restart.
- If no job runs while 15 new reviews come out, a job with `pages=1` misses some. A job with more pages finds them.
- Artists are part of `Release.Key()`, so a tag edited after a scrape can change a release's ID.
