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
	statusTimeout        = 5 * time.Second
	flushTimeout         = time.Minute
	shutdownFlushTimeout = 5 * time.Second
	shutdownDrainTimeout = 3 * time.Second
)

var ErrRunning = errors.New("a job is already running")

type ScrapeFunc func(ctx context.Context, pages int) (releases <-chan *models.Release, results func() []events.SourceResult)

type Runner struct {
	ctx     context.Context
	pub     events.Publisher
	scrape  ScrapeFunc
	running atomic.Bool
	wg      sync.WaitGroup
}

func NewRunner(ctx context.Context, pub events.Publisher, scrape ScrapeFunc) *Runner {
	return &Runner{ctx: ctx, pub: pub, scrape: scrape}
}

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

func (r *Runner) Wait() { r.wg.Wait() }

func (r *Runner) run(j events.Job) {
	log.Printf("job %s: started, pages=%d", j.JobID, j.Pages)

	var mu sync.Mutex
	var published, failed int64
	publishedBySource := map[models.SourceName]int64{}
	pubCtx := context.WithoutCancel(r.ctx)
	releases, results := r.scrape(r.ctx, j.Pages)

	publish := func(rel *models.Release) {
		e := events.Release{ID: rel.Key(), JobID: j.JobID, Release: rel, ScrapedAt: time.Now().UTC()}
		r.pub.PublishRelease(pubCtx, e, func(err error) {
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				log.Printf("job %s: publish %q: %v", j.JobID, rel.Name, err)
				failed++
				return
			}
			published++
			publishedBySource[rel.Source]++
		})
	}

loop:
	for {
		select {
		case <-r.ctx.Done():
			publishScraped(releases, publish)
			break loop
		case rel, ok := <-releases:
			if !ok {
				break loop
			}
			publish(rel)
		}
	}

	timeout := flushTimeout
	if r.ctx.Err() != nil {
		timeout = shutdownFlushTimeout
	}
	flushCtx, cancel := context.WithTimeout(pubCtx, timeout)
	defer cancel()
	flushErr := r.pub.Flush(flushCtx)

	j.Sources = results()
	mu.Lock()
	j.Published, j.Errors = published, failed
	for i := range j.Sources {
		j.Sources[i].Published = publishedBySource[j.Sources[i].Source]
	}
	mu.Unlock()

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
	for _, s := range j.Sources {
		if s.Error != "" {
			log.Printf("job %s: %s: published=%d failed_fetches=%d error=%q", j.JobID, s.Source, s.Published, s.FailedFetches, s.Error)
		}
	}
	log.Printf("job %s: %s, published=%d errors=%d %s", j.JobID, j.Status, j.Published, j.Errors, j.Error)
}

func publishScraped(releases <-chan *models.Release, publish func(*models.Release)) {
	timeout := time.After(shutdownDrainTimeout)
	for {
		select {
		case rel, ok := <-releases:
			if !ok {
				return
			}
			publish(rel)
		case <-timeout:
			return
		}
	}
}

func (r *Runner) publishStatus(j events.Job) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.ctx), statusTimeout)
	defer cancel()
	j.Timestamp = time.Now().UTC()
	return r.pub.PublishJob(ctx, j)
}
