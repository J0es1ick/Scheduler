package support

import (
	"context"
)

type SupportRequestStore interface {
	Create(ctx context.Context, id, userID, requestType, details string) error
}
