package usersync

import (
	"context"
	"errors"
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"
)

type deliveryReceipt struct{ action string }

func (r *deliveryReceipt) Ack(uint64, bool) error { r.action = "ack"; return nil }
func (r *deliveryReceipt) Nack(_ uint64, multiple, requeue bool) error {
	if multiple || requeue {
		r.action = "unexpected nack"
	} else {
		r.action = "dead letter"
	}
	return nil
}
func (r *deliveryReceipt) Reject(uint64, bool) error { r.action = "reject"; return nil }

func TestSettleDelivery(t *testing.T) {
	transient := errors.New("database unavailable")
	for _, tc := range []struct {
		name    string
		stopped bool
		err     error
		want    string
	}{
		{"shutdown during retry", true, transient, ""},
		{"temporary attempts exhausted", false, transient, "dead letter"},
		{"invalid event", true, errInvalidMessage, "dead letter"},
		{"completed during shutdown", true, nil, "ack"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.stopped {
				cancel()
			}
			receipt := &deliveryReceipt{}
			settleDelivery(ctx, amqp.Delivery{Acknowledger: receipt}, tc.err)
			if receipt.action != tc.want {
				t.Fatalf("disposition = %q, want %q", receipt.action, tc.want)
			}
		})
	}
}
