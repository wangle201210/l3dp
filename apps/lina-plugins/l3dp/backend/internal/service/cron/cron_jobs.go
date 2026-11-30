// This file binds bounded recovery and the agreed weekly cutoff through the native six-field GoFrame scheduler.

package cron

import (
	"context"
	"errors"
	"time"

	"lina-core/pkg/logger"
)

// Start delegates lifecycle and concurrency policy to the official host scheduler.
func (s *serviceImpl) Start(ctx context.Context) error {
	if err := s.jobs.AddWithMetadata(ctx, "# */1 * * * *", "l3dp-recovery", "Printing recovery", "Parse models and reconcile pending payments, refunds and shipments", s.recover); err != nil {
		return err
	}
	return s.jobs.AddWithMetadata(ctx, "# */1 * * * *", "l3dp-weekly-settlement", "Merchant weekly settlement", "Generate statements at Shanghai Monday midnight", s.settle)
}

// recover runs independent bounded consumers in a fixed order and retains all failures for host execution logs.
func (s *serviceImpl) recover(ctx context.Context) error {
	var failures []error
	for _, job := range []struct {
		name string
		run  func(context.Context, int) error
		max  int
	}{
		{"models", s.models.ProcessPending, 20},
		{"payments", s.payments.ProcessPending, 50},
		{"shipments", s.shipments.ProcessPending, 50},
	} {
		if err := job.run(ctx, job.max); err != nil {
			logger.Warningf(ctx, "l3dp %s recovery needs attention: %v", job.name, err)
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// settlementDue checks Shanghai explicitly because gcron does not support a CRON_TZ prefix.
func (s *serviceImpl) settlementDue(now time.Time) bool {
	local := now.In(s.zone)
	return local.Weekday() == time.Monday && local.Hour() == 0 && local.Minute() == 0
}

// settle only generates the just-closed week; manual generation and later weeks recover missed orders idempotently.
func (s *serviceImpl) settle(ctx context.Context) error {
	if !s.settlementDue(time.Now()) {
		return nil
	}
	return s.finance.GenerateClosedWeek(ctx)
}
