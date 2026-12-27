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

	Sources []SourceResult `json:"sources,omitempty"`
}

type SourceResult struct {
	Source        models.SourceName `json:"source"`
	Published     int64             `json:"published"`
	FailedFetches int64             `json:"failed_fetches"`
	Error         string            `json:"error,omitempty"`
}

type Publisher interface {
	PublishRelease(ctx context.Context, r Release, done func(error))
	PublishJob(ctx context.Context, j Job) error
	Flush(ctx context.Context) error
}

type Kafka struct {
	client *kgo.Client
}

func NewKafka(brokers []string) (*Kafka, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.AllowAutoTopicCreation(),
		kgo.DialTimeout(2*time.Second),
		kgo.UnknownTopicRetries(-1),
		kgo.RecordDeliveryTimeout(30*time.Second),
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
