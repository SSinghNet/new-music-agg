# 9. Pitchfork compilations are by Various Artists

## Status

Accepted, 2026-12-28.

## Context

Pitchfork lists no artist for compilations. They were only logged, so they never reached the catalog. The owner chose to add them.

## Decision

- An album without an artist is published with the artist "Various Artists", the name MusicBrainz uses.
- If no album on a page has an artist, the page is skipped and logged, because then the site has probably changed.
- A track without an artist is still only logged.

## Consequences

- `music-metadata` looks a compilation up under Various Artists. One that it does not match goes to the pending items of `music-central`.
- A single album whose artist cannot be read is published as a compilation.
