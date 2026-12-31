package job

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/events"
	"github.com/SSinghNet/new-music-agg/internal/models"
)

type fakePublisher struct {
	mu       sync.Mutex
	jobs     []events.Job
	releases []events.Release
	jobErr   error
	failName string
}

func (f *fakePublisher) PublishRelease(_ context.Context, r events.Release, done func(error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Name == f.failName {
		done(errors.New("boom"))
		return
	}
	f.releases = append(f.releases, r)
	done(nil)
}

func (f *fakePublisher) PublishJob(_ context.Context, j events.Job) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.jobErr != nil {
		return f.jobErr
	}
	f.jobs = append(f.jobs, j)
	return nil
}

func (f *fakePublisher) Flush(context.Context) error { return nil }

func noResults() []events.SourceResult { return nil }

func scrapeNames(names ...string) ScrapeFunc {
	return func(context.Context, int) (<-chan *models.Release, func() []events.SourceResult) {
		out := make(chan *models.Release, len(names))
		for _, n := range names {
			out <- &models.Release{Name: n, Artists: []string{"A"}}
		}
		close(out)
		return out, noResults
	}
}

func checkJobs(t *testing.T, jobs []events.Job, id string, status events.JobStatus, published, errs int64) {
	t.Helper()
	if len(jobs) != 2 || jobs[0].Status != events.JobStarted {
		t.Fatalf("want started and final events, got %+v", jobs)
	}
	got := jobs[1]
	if got.JobID != id || got.Pages != 3 || got.Status != status || got.Published != published || got.Errors != errs {
		t.Errorf("unexpected final event: %+v", got)
	}
}

func TestCompleted(t *testing.T) {
	pub := &fakePublisher{failName: "bad"}
	r := NewRunner(t.Context(), pub, scrapeNames("one", "bad", "two"))
	id, err := r.Start(3)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	checkJobs(t, pub.jobs, id, events.JobCompleted, 2, 1)
	for _, rel := range pub.releases {
		if rel.JobID != id || rel.ID != rel.Key() {
			t.Errorf("unexpected release event: %+v", rel)
		}
	}
}

func TestFailedWhenNothingPublished(t *testing.T) {
	pub := &fakePublisher{}
	r := NewRunner(t.Context(), pub, scrapeNames())
	id, err := r.Start(3)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	checkJobs(t, pub.jobs, id, events.JobFailed, 0, 0)
}

func TestSingleJobAndShutdown(t *testing.T) {
	pub := &fakePublisher{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	blocked := func(context.Context, int) (<-chan *models.Release, func() []events.SourceResult) {
		return make(chan *models.Release), func() []events.SourceResult {
			return []events.SourceResult{{Source: models.SourceNPR, FailedFetches: 1, Error: "fetch feed"}}
		}
	}
	r := NewRunner(ctx, pub, blocked)
	id, err := r.Start(3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Start(3); !errors.Is(err, ErrRunning) {
		t.Errorf("want ErrRunning, got %v", err)
	}
	cancel()
	r.Wait()
	checkJobs(t, pub.jobs, id, events.JobFailed, 0, 0)
	want := []events.SourceResult{{Source: models.SourceNPR, FailedFetches: 1, Error: "fetch feed"}}
	if !slices.Equal(pub.jobs[1].Sources, want) {
		t.Errorf("got sources %+v, want %+v", pub.jobs[1].Sources, want)
	}
}

func TestFinalMessageCountsDeliveredReleasesPerSource(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)

	scrape := func(context.Context, int) (<-chan *models.Release, func() []events.SourceResult) {
		out := make(chan *models.Release, 4)
		out <- &models.Release{Name: "one", Source: models.SourcePitchfork}
		out <- &models.Release{Name: "two", Source: models.SourcePitchfork}
		out <- &models.Release{Name: "bad", Source: models.SourcePitchfork}
		out <- &models.Release{Name: "three", Source: models.SourceXXL}
		close(out)
		return out, func() []events.SourceResult {
			return []events.SourceResult{
				{Source: models.SourceNPR, FailedFetches: 1, Error: "fetch feed: timeout"},
				{Source: models.SourcePitchfork},
				{Source: models.SourceXXL},
			}
		}
	}
	pub := &fakePublisher{failName: "bad"}
	r := NewRunner(t.Context(), pub, scrape)
	id, err := r.Start(3)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	checkJobs(t, pub.jobs, id, events.JobCompleted, 3, 1)

	started, err := json.Marshal(pub.jobs[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(started), "sources") {
		t.Errorf("started message has sources: %s", started)
	}
	sources, err := json.Marshal(pub.jobs[1].Sources)
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"source":"NPR","published":0,"failed_fetches":1,"error":"fetch feed: timeout"},` +
		`{"source":"Pitchfork","published":2,"failed_fetches":0},` +
		`{"source":"XXL","published":1,"failed_fetches":0}]`
	if string(sources) != want {
		t.Errorf("got  %s\nwant %s", sources, want)
	}
	if got := strings.Count(logs.String(), "failed_fetches="); got != 1 {
		t.Errorf("logged %d sites with trouble, want 1: %s", got, logs.String())
	}
}

func TestStartErrorReleasesLock(t *testing.T) {
	pub := &fakePublisher{jobErr: errors.New("kafka down")}
	r := NewRunner(t.Context(), pub, scrapeNames("one"))
	if _, err := r.Start(3); err == nil || errors.Is(err, ErrRunning) {
		t.Fatalf("want publish error, got %v", err)
	}
	pub.jobErr = nil
	if _, err := r.Start(3); err != nil {
		t.Fatalf("lock not released: %v", err)
	}
	r.Wait()
}

func TestShutdownStillPublishesScrapedReleases(t *testing.T) {
	names := make([]string, 100)
	for i := range names {
		names[i] = strconv.Itoa(i)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	pub := &fakePublisher{}
	r := NewRunner(ctx, pub, scrapeNames(names...))
	id, err := r.Start(3)
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	checkJobs(t, pub.jobs, id, events.JobFailed, 100, 0)
}

func TestShutdownWaitsBrieflyForPagesBeingScraped(t *testing.T) {
	tests := []struct {
		name          string
		pageTakes     time.Duration
		wantPublished int64
		wantWait      time.Duration
	}{
		{"page finishes in time", 2 * time.Second, 30, 2 * time.Second},
		{"page takes too long", time.Minute, 0, 3 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				scrape := func(context.Context, int) (<-chan *models.Release, func() []events.SourceResult) {
					out := make(chan *models.Release, 30)
					go func() {
						defer close(out)
						time.Sleep(tt.pageTakes)
						for range 30 {
							out <- &models.Release{Name: "late", Artists: []string{"A"}}
						}
					}()
					return out, noResults
				}
				pub := &fakePublisher{}
				r := NewRunner(ctx, pub, scrape)
				id, err := r.Start(3)
				if err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				start := time.Now()
				cancel()
				r.Wait()
				checkJobs(t, pub.jobs, id, events.JobFailed, tt.wantPublished, 0)
				if waited := time.Since(start); waited != tt.wantWait {
					t.Errorf("waited %s, want %s", waited, tt.wantWait)
				}
				time.Sleep(tt.pageTakes)
			})
		})
	}
}
