# 5. Split Needle Drop artists using post tags

## Status

Accepted. Recorded 2026-12-20.

## Context

Needle Drop review titles join collaborators with `&`, `x`, `,` or `with`. Band names use the same separators, such as "King Gizzard & The Lizard Wizard" and "Tyler, the Creator". The title alone cannot tell them apart. Each post in the listing also has tags, which usually include one for each artist.

## Decision

`internal/scraper/needledrop.go` splits the artist text only when every part matches a tag on the post. Otherwise it keeps the text as one artist.

## Consequences

- Collaborators stay joined when a tag is missing or misspelled.
- Artists are part of `Release.Key()`, so a tag edited after a scrape can change a release's ID.
