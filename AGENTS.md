# new-music-agg

Go service that scrapes new music releases and publishes them to Kafka. `POST /scrape?pages=N` (1 to 50) starts one background job.

- `cmd/server`: HTTP handler and shutdown
- `internal/job`: runs one job at a time and reports its status
- `internal/scraper`: one file per site, started from `Run` in `scraper.go`
- `internal/events`: Kafka topics, messages and producer
- `internal/models`: the `Release` type and its key

To add or repair a scraper, use the `scraper` skill in `.agents/skills/scraper/SKILL.md`.

## Commands

```sh
go run ./cmd/server
go build ./...
go vet ./...
```

Running the server needs Kafka, at `localhost:9092` unless `KAFKA_BROKERS` is set. The compose file is in the parent `music-platform` repo. `PORT` defaults to 8080.

Offline tests:

```sh
go test ./cmd/... ./internal/job ./internal/models
go test ./internal/scraper -run TestParse
```

The other `internal/scraper` tests call live sites. A failure there can mean a site change or a network problem, so check which before editing code.

## Contracts

Topic names, JSON field names and `Release.Key()` are visible to Kafka consumers. Do not change them unless the task asks for it.

## Comments and decisions

- Write no comments in code. This includes doc comments, TODOs and commented-out code. The only exceptions are functional directives such as `//go:build` and generated markers such as `// indirect` in `go.mod`.
- Use names and tests to make code clear. Check Go code with `grep -rnE '(^|[[:space:]])//|/\*' --include='*.go' .`, which should print nothing but directives.
- Record why a decision was made in `docs/adr/NNNN-title.md`, with Status, Context, Decision and Consequences. Write one only for a real decision.
- Never invent a reason. If the reason is not in the code, history or an ADR, ask.
- Read the relevant ADRs before changing behaviour they cover.
