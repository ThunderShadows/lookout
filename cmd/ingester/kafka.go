package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// kafka reads one topic as a member of a consumer group.
type kafka struct{ client *kgo.Client }

func newKafka(brokers []string, topic, group string) (*kafka, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumeTopics(topic),
		kgo.ConsumerGroup(group),
		// A new group starts with the oldest event, not only with new ones.
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		// Auto-commit could mark events as done before they are in ClickHouse.
		kgo.DisableAutoCommit(),
		// Another member must not take over a partition between our insert and
		// our commit.
		kgo.BlockRebalanceOnPoll(),
		// After a crash, Kafka keeps the partitions for the dead member this
		// long before the restarted one gets them. The default is 45 s.
		kgo.SessionTimeout(10*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka client: %w", err)
	}
	return &kafka{client: client}, nil
}

func (k *kafka) Close() { k.client.CloseAllowingRebalance() }

// Poll implements source.
func (k *kafka) Poll(ctx context.Context, limit int) ([]message, error) {
	fetches := k.client.PollRecords(ctx, limit)
	messages := make([]message, 0, fetches.NumRecords())
	fetches.EachRecord(func(r *kgo.Record) {
		messages = append(messages, message{Value: r.Value, Partition: r.Partition, Offset: r.Offset})
	})
	var errs []error
	fetches.EachError(func(topic string, partition int32, err error) {
		errs = append(errs, fmt.Errorf("%s/%d: %w", topic, partition, err))
	})
	return messages, errors.Join(errs...)
}

// Commit implements source.
func (k *kafka) Commit(ctx context.Context) error {
	defer k.client.AllowRebalance()
	if err := k.client.CommitUncommittedOffsets(ctx); err != nil {
		return fmt.Errorf("commit offsets: %w", err)
	}
	return nil
}
