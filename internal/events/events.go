package events

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/SSinghNet/new-music-agg/internal/models"

	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	TopicReleases = "releases"
	TopicJobs     = "scrape-jobs"
)

type JobStatus string

const (
	JobStarted   JobStatus = "started"
	JobCompleted JobStatus = "completed"
	JobFailed    JobStatus = "failed"
)

// Release is the message published for each scraped release. ID is stable
// across jobs, so consumers can use it to dedupe.
type Release struct {
	ID    string `json:"id"`
	JobID string `json:"job_id"`
	*models.Release
	ScrapedAt time.Time `json:"scraped_at"`
}

type Job struct {
	JobID     string    `json:"job_id"`
	Status    JobStatus `json:"status"`
	Pages     int       `json:"pages"`
	Published int64     `json:"published"`
	Errors    int64     `json:"errors"`
	Error     string    `json:"error,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type Publisher interface {
	// PublishRelease queues a release and calls done once it is delivered or fails.
	PublishRelease(ctx context.Context, r Release, done func(error))
	// PublishJob blocks until the event is delivered or fails.
	PublishJob(ctx context.Context, j Job) error
	// Flush blocks until every queued release is delivered or fails.
	Flush(ctx context.Context) error
}

type Kafka struct {
	client *kgo.Client
}

func NewKafka(brokers []string) (*Kafka, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.AllowAutoTopicCreation(),
		// Keeps requests from hanging on an unreachable broker.
		kgo.DialTimeout(2*time.Second),
		// Topic creation takes a moment; the delivery timeout bounds the retries.
		kgo.UnknownTopicRetries(-1),
		kgo.RecordDeliveryTimeout(30*time.Second),
		// Without this, records in flight when Kafka dies never time out.
		kgo.AllowIdempotentProduceCancellation(),
	)
	if err != nil {
		return nil, err
	}
	return &Kafka{client: client}, nil
}

func (k *Kafka) Close() { k.client.Close() }

func (k *Kafka) PublishRelease(ctx context.Context, r Release, done func(error)) {
	value, err := json.Marshal(r)
	if err != nil {
		done(fmt.Errorf("marshal release: %w", err))
		return
	}
	rec := &kgo.Record{Topic: TopicReleases, Key: []byte(r.ID), Value: value}
	k.client.Produce(ctx, rec, func(_ *kgo.Record, err error) { done(err) })
}

func (k *Kafka) PublishJob(ctx context.Context, j Job) error {
	value, err := json.Marshal(j)
	if err != nil {
		return fmt.Errorf("marshal job: %w", err)
	}
	rec := &kgo.Record{Topic: TopicJobs, Key: []byte(j.JobID), Value: value}
	return k.client.ProduceSync(ctx, rec).FirstErr()
}

func (k *Kafka) Flush(ctx context.Context) error { return k.client.Flush(ctx) }
