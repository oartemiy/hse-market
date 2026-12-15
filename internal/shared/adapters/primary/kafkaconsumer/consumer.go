package kafkaconsumer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/segmentio/kafka-go"
)

type event interface {
	Validate() error
}

type Consumer struct {
	reader *kafka.Reader
	handle func(context.Context, []byte) error
	topic  string
}

var errInvalidEvent = errors.New("invalid Kafka event")

func New[E event](brokers []string, topic, group string, handle func(context.Context, E) error) *Consumer {
	return &Consumer{
		reader: kafka.NewReader(kafka.ReaderConfig{
			Brokers: brokers, Topic: topic, GroupID: group,
			StartOffset: kafka.FirstOffset, MaxWait: time.Second,
		}),
		topic: topic,
		handle: func(ctx context.Context, body []byte) error {
			var message E
			if err := json.Unmarshal(body, &message); err != nil {
				return errors.Join(errInvalidEvent, err)
			}
			if err := message.Validate(); err != nil {
				return errors.Join(errInvalidEvent, err)
			}
			return handle(ctx, message)
		},
	}
}

func (c *Consumer) Run(ctx context.Context) {
	defer c.reader.Close()

	for ctx.Err() == nil {
		message, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("Kafka fetch failed", "topic", c.topic, "error", err)
				pause(ctx)
			}
			continue
		}

		// Finish handling this record before fetching any later offset.
		for ctx.Err() == nil {
			attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = c.handle(attempt, message.Value)
			cancel()
			if err == nil {
				break
			}
			if errors.Is(err, errInvalidEvent) {
				slog.Error("skipping invalid Kafka event", "topic", c.topic,
					"partition", message.Partition, "offset", message.Offset, "error", err)
				break
			}
			if ctx.Err() == nil {
				slog.Warn("Kafka event handling failed", "topic", c.topic, "error", err)
				pause(ctx)
			}
		}

		for ctx.Err() == nil {
			attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = c.reader.CommitMessages(attempt, message)
			cancel()
			if err == nil {
				break
			}
			if ctx.Err() == nil {
				slog.Warn("Kafka offset commit failed", "topic", c.topic, "error", err)
				pause(ctx)
			}
		}
	}
}

func pause(ctx context.Context) {
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
