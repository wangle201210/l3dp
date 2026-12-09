// This file dispatches committed, due models through GoFrame's pool without retaining request state or creating a second durable queue.

package modeling

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/net/gtrace"
	"github.com/gogf/gf/v2/os/gctx"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// registeredModel projects registration before submitting eligible work; caller transactions must become visible through normal recovery after commit.
func (s *serviceImpl) registeredModel(ctx context.Context, row *entity.Model) (Model, error) {
	if !geometry.ValidFormat(row.Extension) {
		return Model{}, domain.Invalid()
	}
	model, err := modelProjection(row)
	if err != nil {
		return Model{}, err
	}
	if row.ParseStatus != string(domain.ReviewPending) ||
		(row.NextActionAt != nil && row.NextActionAt.After(time.Now().UTC())) ||
		gdb.TXFromCtx(ctx, dao.Model.DB().GetGroup()) != nil {
		return model, nil
	}
	s.enqueueParse(ctx, row.Id)
	return model, nil
}

// enqueueParse bounds admission before using the framework pool; enqueue failure never reverses a successful registration.
func (s *serviceImpl) enqueueParse(ctx context.Context, id int64) {
	s.enqueueParseAt(ctx, id, time.Time{})
}

// enqueueParseAt shares admission with immediate work; waiting never occupies the parser pool or permit.
func (s *serviceImpl) enqueueParseAt(ctx context.Context, id int64, due time.Time) {
	select {
	case s.parseAdmission <- struct{}{}:
	default:
		logger.Debugf(ctx, "model %d remains pending for recovery: immediate parser is full", id)
		return
	}
	// A fresh context carries only tracing, never the HTTP request, cancellation or transaction values.
	taskCtx := gctx.New()
	if traceID := gtrace.GetTraceID(ctx); traceID != "" {
		traced, err := gtrace.WithTraceID(taskCtx, traceID)
		if err != nil {
			logger.Warningf(ctx, "model %d could not inherit its trace: %v", id, err)
		} else {
			taskCtx = traced
		}
	}
	submit := func() {
		err := s.parsePool.AddWithRecover(taskCtx, func(workerCtx context.Context) {
			defer func() { <-s.parseAdmission }()
			if err := s.Process(workerCtx, id); err != nil {
				logger.Warningf(workerCtx, "model %d immediate parsing needs recovery: %v", id, err)
			}
		}, func(workerCtx context.Context, exception error) {
			logger.Errorf(workerCtx, "model %d immediate parser panicked: %v", id, exception)
		})
		if err != nil {
			<-s.parseAdmission
			logger.Warningf(taskCtx, "model %d remains pending after parser submission failed: %v", id, err)
		}
	}
	if delay := time.Until(due); delay > 0 {
		// GoFrame's tick-based AddOnce can fire before the durable deadline. The standard
		// one-shot timer never intentionally fires early; execution still uses the shared framework pool.
		time.AfterFunc(delay, submit)
		return
	}
	submit()
}
