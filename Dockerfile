FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out /app
EXPOSE 8080
ENTRYPOINT ["/app"]
