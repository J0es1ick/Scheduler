package metrics

import (
	"context"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type MetricsStore interface {
	Get(ctx context.Context) (*domain.ServiceMetrics, error)
}
