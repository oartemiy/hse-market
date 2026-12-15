package delivery

import "context"

type Message struct {
	Topic string
	Key   string
	Body  []byte
}

// Outbox and Publisher are secondary ports for the relay.
type Outbox interface {
	DeliverNext(context.Context, func(context.Context, Message) error) (bool, error)
}

type Publisher interface {
	Publish(context.Context, Message) error
}

type Relay struct {
	outbox    Outbox
	publisher Publisher
}

func NewRelay(outbox Outbox, publisher Publisher) *Relay {
	return &Relay{outbox: outbox, publisher: publisher}
}

func (r *Relay) DeliverNext(ctx context.Context) (bool, error) {
	return r.outbox.DeliverNext(ctx, r.publisher.Publish)
}
