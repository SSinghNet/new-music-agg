package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/events"
	"github.com/SSinghNet/new-music-agg/internal/job"
	"github.com/SSinghNet/new-music-agg/internal/scraper"
)

const (
	defaultPages = 1
	maxPages     = 50
)

func main() {
	kafka, err := events.NewKafka(strings.Split(envOr("KAFKA_BROKERS", "localhost:9092"), ","))
	if err != nil {
		log.Fatalf("kafka: %v", err)
	}
	defer kafka.Close()

	jobCtx, cancelJob := context.WithCancel(context.Background())
	defer cancelJob()
	runner := job.NewRunner(jobCtx, kafka, scraper.Run)

	srv := &http.Server{
		Addr:              ":" + envOr("PORT", "8080"),
		Handler:           newHandler(runner.Start),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	<-sigCtx.Done()
	log.Print("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
	cancelJob()
	runner.Wait()
}

func newHandler(start func(pages int) (string, error)) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /scrape", func(w http.ResponseWriter, r *http.Request) {
		pages := defaultPages
		if v := r.URL.Query().Get("pages"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > maxPages {
				writeError(w, http.StatusBadRequest, "pages must be an integer from 1 to "+strconv.Itoa(maxPages))
				return
			}
			pages = n
		}

		id, err := start(pages)
		switch {
		case errors.Is(err, job.ErrRunning):
			writeError(w, http.StatusConflict, err.Error())
		case err != nil:
			log.Printf("start job: %v", err)
			writeError(w, http.StatusServiceUnavailable, "kafka is unavailable")
		default:
			writeJSON(w, http.StatusAccepted, map[string]string{"job_id": id, "status": string(events.JobStarted)})
		}
	})
	return http.NewCrossOriginProtection().Handler(mux)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
