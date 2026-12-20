# 3. Stable release key

## Status

Accepted. Recorded 2026-12-20 from existing code comments.

## Context

Later jobs scrape the same releases again. Consumers need an ID that stays the same across jobs so they can dedupe.

## Decision

`Release.Key()` in `internal/models/release.go` is a SHA-256 hash of the source, release type, artists and name. Case, surrounding whitespace and artist order are normalized. The fields are encoded as JSON before hashing to keep field boundaries unambiguous.

## Consequences

- Changing the fields or normalization changes the IDs, so consumers would see existing releases as new.
- The source is part of the key, so the same release from two sites has two IDs.
