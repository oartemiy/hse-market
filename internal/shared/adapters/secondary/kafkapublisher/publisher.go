package kafkapublisher

import (
	"context"
	"time"

	"github.com/segmentio/kafka-go"

	"hse-market/internal/shared/delivery"
)

type Publisher struct {
	writer *kafka.Writer
}

func New(brokers []string) *Publisher {
	return &Publisher{writer: &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: 10 * time.Millisecond,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		MaxAttempts:  1,
	}}
}

func (p *Publisher) Publish(ctx context.Context, message delivery.Message) error {
	return p.writer.WriteMessages(ctx, kafka.Message{
		Topic: message.Topic, Key: []byte(message.Key), Value: message.Body,
	})
}

func (p *Publisher) Close() error {
	return p.writer.Close()
}
