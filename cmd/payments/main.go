package main

import (
	"context"
	"errors"
	"time"

	"hse-market/internal/payments/adapters/primary/httpapi"
	paymentdb "hse-market/internal/payments/adapters/secondary/postgres"
	"hse-market/internal/payments/application"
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
	store, err := paymentdb.New(startup, db)
	cancel()
	if err != nil {
		return err
	}

	service := application.New(store)
	publisher := kafkapublisher.New(brokers)
	defer publisher.Close()
	relay := delivery.NewRelay(postgres.NewOutbox(db), publisher)
	var requests application.PaymentRequests = service
	var pending application.PendingPayments = service
	consumer := kafkaconsumer.New(brokers, contracts.PaymentRequestedTopic, "payments-payment-requests-v1", requests.AcceptPayment)

	return bootstrap.Serve(ctx, httpapi.New(service), consumer.Run, func(ctx context.Context) {
		worker.Poll(ctx, "payments-inbox", pending.ProcessNextPayment)
	}, func(ctx context.Context) {
		worker.Poll(ctx, "payments-outbox", relay.DeliverNext)
	})
}
