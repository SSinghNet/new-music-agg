# 1. Bound Kafka producer waits

## Status

Accepted. Recorded 2026-12-20 from existing code comments.

## Context

Requests could hang on an unreachable broker. Automatic topic creation takes a moment, so the first records can see an unknown topic. Records in flight when Kafka dies never time out by default.

## Decision

In `internal/events/events.go`, the producer:

- uses a 2 second dial timeout
- retries unknown topics without a count limit, and relies on a 30 second record delivery timeout to bound those retries
- allows idempotent produce cancellation, so in-flight records can time out

## Consequences

The delivery timeout and the unlimited topic retries depend on each other. Removing the timeout leaves the retries unbounded.
