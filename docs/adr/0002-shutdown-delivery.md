# 2. Deliver scraped releases during shutdown

## Status

Accepted. Recorded 2026-12-20 from existing code comments.

## Context

A shutdown can interrupt a running job. Releases already scraped should still be delivered, but the flush has to fit in the container's stop grace period.

## Decision

In `internal/job/runner.go`, publishing uses a context that shutdown does not cancel. The flush timeout is 1 minute normally and 5 seconds during shutdown. An interrupted job is reported as failed.

## Consequences

Shutdown can take up to 6 seconds for the HTTP server, 5 for the flush and 5 for the final status. `stop_grace_period` in the parent repo's `docker-compose.yml` is 20 seconds. Check these together when changing any of them.
