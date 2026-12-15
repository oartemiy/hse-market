package main

import (
	"context"
	"errors"
	"time"

	"hse-market/internal/orders/adapters/primary/httpapi"
	orderdb "hse-market/internal/orders/adapters/secondary/postgres"
	"hse-market/internal/orders/application"
	"hse-market/internal/shared/adapters/primary/kafkaconsumer"
	"hse-market/internal/shared/adapters/primary/worker"
	"hse-market/internal/shared/adapters/secondary/kafkapublisher"
	"hse-market/internal/shared/adapters/secondary/postgres"
	"hse-market/internal/shared/bootstrap"
	"hse-market/internal/shared/contracts"
	"hse-market/internal/shared/delivery"
)

func main() {
	bootstrap.Main(run)
}

func run(ctx context.Context) error {
	brokers := bootstrap.Brokers()
	if len(brokers) == 0 {
		return errors.New("KAFKA_BROKERS must contain at least one broker")
	}

	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	db, err := bootstrap.OpenDatabase(startup)
	if err != nil {
		return err
	}
	defer db.Close()
	store, err := orderdb.New(startup, db)
	cancel()
	if err != nil {
		return err
	}

	service := application.New(store)
	publisher := kafkapublisher.New(brokers)
	defer publisher.Close()
	relay := delivery.NewRelay(postgres.NewOutbox(db), publisher)
	var results application.PaymentResults = service
	consumer := kafkaconsumer.New(brokers, contracts.PaymentCompletedTopic, "orders-payment-results-v1", results.ApplyPaymentResult)

	return bootstrap.Serve(ctx, httpapi.New(service), consumer.Run, func(ctx context.Context) {
		worker.Poll(ctx, "orders-outbox", relay.DeliverNext)
	})
}
