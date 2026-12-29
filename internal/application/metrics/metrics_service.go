package metrics

import (
	"context"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type MetricsService struct {
	repo MetricsStore
}

func NewMetricsService(repo MetricsStore) *MetricsService {
	return &MetricsService{repo: repo}
}

func (s *MetricsService) Get(ctx context.Context) (*domain.ServiceMetrics, error) {
	return s.repo.Get(ctx)
}
