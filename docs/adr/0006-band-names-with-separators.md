# 6. Keep band names with separators whole

## Status

Accepted. Recorded 2026-12-20.

## Context

Stereogum, NPR and XXL join collaborators with `&`, `,` or `and`, and band names such as "Mumford & Sons" and "Tyler, The Creator" use the same separators. Stereogum articles have artist tags, but its listing pages do not. The NPR feed has no tags. In a sample of 10 pages, `& The ...` in NPR was a band name except for The Alchemist, while `and The ...` in XXL was always a collaborator. Commas in NPR artists separated collaborators, except in "Tyler, The Creator".

## Decision

- `internal/scraper/stereogum.go` fetches the article when the artist text has a separator, and splits only when every part matches a tag. Otherwise it keeps the text as one artist. This is the rule from ADR 5.
- `internal/scraper/npr.go` keeps `& The ...`, `& Sons` and `& Co.` joined, except for The Alchemist. It splits on other `&` and on commas.
- `internal/scraper/xxl.go` splits on `&`, `,` and `and`.
- Both keep the names in `commaArtists` in `internal/scraper/scraper.go` whole.

## Consequences

- Stereogum makes one extra request for each title with a separator.
- If that request fails or a tag is missing, collaborators stay joined. Artists are part of `Release.Key()`, so the release gets a different ID than it would with tags.
- A new NPR collaborator whose name starts with "The", a new NPR band name with a comma, or a new XXL band name with any separator, needs another exception.
