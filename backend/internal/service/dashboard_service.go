package service

import (
	"context"
	"fmt"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
)

const (
	dashboardQueueSize    = 5
	dashboardLowStockSize = 12
)

type DashboardService struct {
	dashboard *repository.DashboardRepo
	quotes    *repository.QuoteRepo
}

func NewDashboardService(d *repository.DashboardRepo, q *repository.QuoteRepo) *DashboardService {
	return &DashboardService{dashboard: d, quotes: q}
}

// Summary builds the admin home screen with one query per widget and no
// per-row follow-up. The queries are listed here in plain sight so the count
// is obvious at a glance: six, every load, whatever the data holds.
func (s *DashboardService) Summary(ctx context.Context) (*models.Dashboard, error) {
	byStatus, err := s.dashboard.OrdersByStatus(ctx)
	if err != nil {
		return nil, fmt.Errorf("orders by status: %w", err)
	}
	// Fill the statuses with no orders so the widget keeps its shape.
	for status := range orderTransitions {
		if _, ok := byStatus[status]; !ok {
			byStatus[status] = 0
		}
	}

	today, week, err := s.dashboard.Revenue(ctx)
	if err != nil {
		return nil, fmt.Errorf("revenue: %w", err)
	}

	newQuotes, err := s.quotes.CountNew(ctx)
	if err != nil {
		return nil, fmt.Errorf("count new quotes: %w", err)
	}

	queue, err := s.dashboard.OldestUnfulfilled(ctx, dashboardQueueSize)
	if err != nil {
		return nil, fmt.Errorf("oldest unfulfilled: %w", err)
	}

	lowStock, err := s.dashboard.LowAvailability(ctx, dashboardLowStockSize)
	if err != nil {
		return nil, fmt.Errorf("low availability: %w", err)
	}

	sources, err := s.dashboard.OrdersBySource(ctx)
	if err != nil {
		return nil, fmt.Errorf("orders by source: %w", err)
	}

	return &models.Dashboard{
		OrdersByStatus:       byStatus,
		RevenueTodayPaise:    today,
		RevenueThisWeekPaise: week,
		NewQuoteCount:        newQuotes,
		OldestUnfulfilled:    queue,
		LowAvailability:      lowStock,
		OrdersBySource:       sources,
	}, nil
}
