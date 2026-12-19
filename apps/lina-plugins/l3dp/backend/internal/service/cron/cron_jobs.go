// This file binds bounded recovery and the agreed weekly cutoff through the native six-field GoFrame scheduler.

package cron

import (
	"context"
	"errors"

	"lina-core/pkg/logger"
)

// Start delegates lifecycle and concurrency policy to the official host scheduler.
func (s *serviceImpl) Start(ctx context.Context) error {
	if err := s.jobs.AddWithMetadata(ctx, "0 0 * * * *", "l3dp-model-retention", "Model file retention", "Remove inactive private model files after checking payments and tickets", s.models.CleanupExpired); err != nil {
		return err
	}
	if err := s.jobs.AddWithMetadata(ctx, "# */1 * * * *", "l3dp-model-recovery", "Model parsing recovery", "Retry pending model parsing with independent execution and bounded attempts", s.recoverModels); err != nil {
		return err
	}
	if err := s.jobs.AddWithMetadata(ctx, "# */1 * * * *", "l3dp-refund-recovery", "Refund recovery", "Reconcile full refunds independently of payments", s.recoverRefunds); err != nil {
		return err
	}
	if err := s.jobs.AddWithMetadata(ctx, "# */1 * * * *", "l3dp-order-expiry", "Order expiry", "Reconcile overdue unpaid orders independently of current payments", s.expireOrders); err != nil {
		return err
	}
	if err := s.jobs.AddWithMetadata(ctx, "# */1 * * * *", "l3dp-recovery", "Printing recovery", "Reconcile pending payments and shipments", s.recover); err != nil {
		return err
	}
	if err := s.jobs.AddWithMetadata(ctx, "*/15 * * * * *", "l3dp-staff-alerts", "WeChat staff reminders", "Notify configured employees of new printing tasks", s.alerts.Dispatch); err != nil {
		return err
	}
	return s.jobs.AddWithMetadata(ctx, "# */1 * * * *", "l3dp-weekly-settlement", "Merchant weekly settlement", "Reconcile ungenerated closed weeks using the Shanghai Monday cutoff", s.settle)
}

// expireOrders has its own host deadline so unavailable gateways cannot consume the current payment scan.
func (s *serviceImpl) expireOrders(ctx context.Context) error {
	return s.payments.ProcessExpired(ctx, 50)
}

// recoverRefunds has a separate host job so an exhausted payment scan cannot defer refunds.
func (s *serviceImpl) recoverRefunds(ctx context.Context) error {
	return s.payments.ProcessRefunds(ctx, 50)
}

// recoverModels receives a separate host deadline so slow geometry cannot consume payment or shipment recovery time.
func (s *serviceImpl) recoverModels(ctx context.Context) error {
	return s.models.ProcessPending(ctx, 20)
}

// recover runs independent bounded consumers in a fixed order and retains all failures for host execution logs.
func (s *serviceImpl) recover(ctx context.Context) error {
	var failures []error
	for _, job := range []struct {
		name string
		run  func(context.Context, int) error
		max  int
	}{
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

// settle retries the closed week on every host tick; persisted statements, rather than an in-memory clock gate, record completion.
func (s *serviceImpl) settle(ctx context.Context) error {
	return s.finance.GenerateClosedWeek(ctx)
}
