package worker

import (
	"context"

	"github.com/ronishg27/HookForge/internal/delivery"
)

type DeliveryProcessor interface {
	Process(
		ctx context.Context,
		delivery delivery.Delivery,
	) error
}
