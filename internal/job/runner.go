package job

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/events"
	"github.com/SSinghNet/new-music-agg/internal/models"
)

const (
	statusTimeout = 5 * time.Second
	flushTimeout  = time.Minute
	// On shutdown the flush has to fit in the container's stop grace period.
	shutdownFlushTimeout = 5 * time.Second
)

var ErrRunning = errors.New("a job is already running")

type ScrapeFunc func(ctx context.Context, pages int) <-chan *models.Release

// Runner runs one scraping job at a time.
type Runner struct {
	ctx     context.Context
	pub     events.Publisher
	scrape  ScrapeFunc
	running atomic.Bool
	wg      sync.WaitGroup
}

// NewRunner returns a Runner whose jobs are interrupted when ctx is cancelled.
func NewRunner(ctx context.Context, pub events.Publisher, scrape ScrapeFunc) *Runner {
	return &Runner{ctx: ctx, pub: pub, scrape: scrape}
}

// Start launches a job in the background and returns its ID. It returns
// ErrRunning if one is already in progress.
func (r *Runner) Start(pages int) (string, error) {
	if !r.running.CompareAndSwap(false, true) {
		return "", ErrRunning
	}

	j := events.Job{JobID: rand.Text(), Status: events.JobStarted, Pages: pages}
	if err := r.publishStatus(j); err != nil {
		r.running.Store(false)
		return "", fmt.Errorf("publish job start: %w", err)
	}

	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer r.running.Store(false)
		r.run(j)
	}()
	return j.JobID, nil
}

// Wait blocks until the current job, if any, has finished.
func (r *Runner) Wait() { r.wg.Wait() }

func (r *Runner) run(j events.Job) {
	log.Printf("job %s: started, pages=%d", j.JobID, j.Pages)

	var published, failed atomic.Int64
	// Releases already scraped should still be delivered during shutdown.
	pubCtx := context.WithoutCancel(r.ctx)
	releases := r.scrape(r.ctx, j.Pages)

loop:
	for {
		select {
		case <-r.ctx.Done():
			break loop
		case rel, ok := <-releases:
			if !ok {
				break loop
			}
			e := events.Release{ID: rel.Key(), JobID: j.JobID, Release: rel, ScrapedAt: time.Now().UTC()}
			r.pub.PublishRelease(pubCtx, e, func(err error) {
				if err != nil {
					log.Printf("job %s: publish %q: %v", j.JobID, rel.Name, err)
					failed.Add(1)
					return
				}
				published.Add(1)
			})
		}
	}

	timeout := flushTimeout
	if r.ctx.Err() != nil {
		timeout = shutdownFlushTimeout
	}
	flushCtx, cancel := context.WithTimeout(pubCtx, timeout)
	defer cancel()
	flushErr := r.pub.Flush(flushCtx)

	j.Published, j.Errors = published.Load(), failed.Load()
	j.Status = events.JobFailed
	switch {
	case r.ctx.Err() != nil:
		j.Error = "interrupted by shutdown"
	case flushErr != nil:
		j.Error = fmt.Sprintf("flush: %v", flushErr)
	case j.Published == 0:
		j.Error = "no releases published"
	default:
		j.Status = events.JobCompleted
	}

	if err := r.publishStatus(j); err != nil {
		log.Printf("job %s: publish %s status: %v", j.JobID, j.Status, err)
	}
	log.Printf("job %s: %s, published=%d errors=%d %s", j.JobID, j.Status, j.Published, j.Errors, j.Error)
}

func (r *Runner) publishStatus(j events.Job) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.ctx), statusTimeout)
	defer cancel()
	j.Timestamp = time.Now().UTC()
	return r.pub.PublishJob(ctx, j)
}
