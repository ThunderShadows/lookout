package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/ThunderShadows/lookout/internal/event"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

// kafka writes events to one topic.
type kafka struct {
	client *kgo.Client
	topic  string
}

func newKafka(brokers []string, topic string) (*kafka, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.DefaultProduceTopic(topic),
		// The default, written out because a 202 depends on it: wait until all
		// in-sync replicas have the events.
		kgo.RequiredAcks(kgo.AllISRAcks()),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka client: %w", err)
	}
	return &kafka{client: client, topic: topic}, nil
}

func (k *kafka) Close() { k.client.Close() }

// EnsureTopic creates the topic if it is missing. It keeps trying until ctx
// ends, because Kafka may still be starting.
func (k *kafka) EnsureTopic(ctx context.Context, partitions, replication int) error {
	admin := kadm.NewClient(k.client)
	for {
		try, cancel := context.WithTimeout(ctx, 5*time.Second)
		_, err := admin.CreateTopic(try, int32(partitions), int16(replication), nil, k.topic)
		cancel()
		switch {
		case err == nil:
			slog.Info("topic created", "topic", k.topic, "partitions", partitions, "replication", replication)
			return nil
		case errors.Is(err, kerr.TopicAlreadyExists):
			return k.checkPartitions(ctx, admin, partitions)
		case errors.Is(err, kerr.InvalidReplicationFactor), errors.Is(err, kerr.InvalidPartitions):
			return fmt.Errorf("create topic %s: %w", k.topic, err) // waiting will not help
		}
		slog.Warn("waiting for kafka", "err", err)
		select {
		case <-ctx.Done():
			return fmt.Errorf("create topic %s: %w", k.topic, err)
		case <-time.After(time.Second):
		}
	}
}

// checkPartitions warns when an existing topic differs from the settings. It
// changes nothing: more partitions would send keys to other partitions.
func (k *kafka) checkPartitions(ctx context.Context, admin *kadm.Client, want int) error {
	topics, err := admin.ListTopics(ctx, k.topic)
	if err != nil {
		return fmt.Errorf("look up topic %s: %w", k.topic, err)
	}
	if have := len(topics[k.topic].Partitions); have != want {
		slog.Warn("topic has a different number of partitions than KAFKA_PARTITIONS", "topic", k.topic, "have", have, "want", want)
	}
	return nil
}

// Produce implements producer. Events with the same key, the service name, go
// to the same partition and stay in order.
func (k *kafka) Produce(ctx context.Context, events []event.Event) error {
	records := make([]*kgo.Record, len(events))
	for i, e := range events {
		value, err := json.Marshal(e)
		if err != nil {
			return fmt.Errorf("encode event: %w", err)
		}
		records[i] = &kgo.Record{Key: []byte(e.Service), Value: value, Timestamp: e.Time}
	}

	// The client may keep waiting for records that are already on their way,
	// even after ctx has ended. So we wait on ctx ourselves. Kafka may still
	// store those records; the retry then makes duplicates.
	done := make(chan error, 1)
	go func() { done <- k.client.ProduceSync(ctx, records...).FirstErr() }()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("produce: %w", err)
		}
		return nil
	case <-ctx.Done():
		return fmt.Errorf("produce: %w", ctx.Err())
	}
}
