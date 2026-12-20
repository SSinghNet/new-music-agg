package job

import (
	"context"
	"errors"
	"sync"
	"testing"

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

func scrapeNames(names ...string) ScrapeFunc {
	return func(context.Context, int) <-chan *models.Release {
		out := make(chan *models.Release, len(names))
		for _, n := range names {
			out <- &models.Release{Name: n, Artists: []string{"A"}}
		}
		close(out)
		return out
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
	blocked := func(context.Context, int) <-chan *models.Release { return make(chan *models.Release) }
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
