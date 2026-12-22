// This file processes persisted source geometry with a versioned claim and bounded scheduler recovery.

package modeling

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"io"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
	"time"
)

// maxParseAttempts bounds file-specific execution failures, independently of platform outages.
const maxParseAttempts = 3

// recoveryBatchTimeout leaves headroom within the host's five-minute execution timeout.
const recoveryBatchTimeout = 4 * time.Minute

// errFileTimeout identifies the first deadline to expire even when the synchronous SDK returns after both.
var errFileTimeout = gerror.New("model calculation exceeded its own timeout")

// exhaustedParseDescription preserves sources for platform investigation without exposing internal diagnostics.
const exhaustedParseDescription = "模型解析连续失败，已停止自动重试，请联系平台检查原件或解析服务"

// Process claims a due model before I/O; late workers cannot overwrite a newer version's metrics.
func (s *serviceImpl) Process(ctx context.Context, id int64) error {
	select {
	case s.parsePermit <- struct{}{}:
		defer func() { <-s.parsePermit }()
	case <-ctx.Done():
		return domain.Unavailable(ctx.Err())
	}
	var row *entity.Model
	if err := dao.Model.Ctx(ctx).Where(do.Model{Id: id}).Scan(&row); err != nil {
		return domain.Database(err)
	}
	if row == nil || row.ArchivedAt == nil {
		return domain.NotFound()
	}
	if !geometry.ValidFormat(row.Extension) {
		return domain.Invalid()
	}
	if row.ParseStatus == string(domain.Ready) || row.ParseStatus == string(domain.Failed) {
		return nil
	}
	now := time.Now().UTC()
	if row.NextActionAt != nil && row.NextActionAt.After(now) {
		return nil
	}
	if row.SourceFailureCount >= maxParseAttempts {
		// Do not infer file failures from a host crash or platform retry count.
		if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: id, Version: row.Version, ParseStatus: row.ParseStatus}).Data(do.Model{
			ParseStatus: domain.Failed, ParseError: exhaustedParseDescription, ParsedAt: &now, Version: gdb.Raw("version + 1"),
		}).Update(); err != nil {
			return domain.Database(err)
		}
		return nil
	}
	// Archive reads and SDK execution have separate budgets; storage delays never consume the file's execution time.
	next := now.Add(2*s.config.ParseTimeout + 30*time.Second)
	result, err := dao.Model.Ctx(ctx).Where(do.Model{Id: id, Version: row.Version, ParseStatus: row.ParseStatus}).Data(do.Model{ParseStatus: domain.Processing, Version: gdb.Raw("version + 1"), AttemptCount: gdb.Raw("attempt_count + 1"), LastAttemptAt: &now, NextActionAt: &next}).Update()
	if err != nil {
		return domain.Database(err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return domain.Database(err)
	}
	if changed != 1 {
		return nil
	}
	metrics, parseErr := s.parseArchived(ctx, row)
	finished := time.Now().UTC()
	data := do.Model{ParseVersion: geometry.Version, ParseError: "", ParseStatus: domain.Ready, Version: gdb.Raw("version + 1")}
	recoverable := retryParse(parseErr)
	fileFailure := geometry.IsSourceFailure(parseErr)
	retry := recoverable && (!fileFailure || row.SourceFailureCount+1 < maxParseAttempts)
	if fileFailure {
		data.SourceFailureCount = gdb.Raw("source_failure_count + 1")
	}
	if parseErr != nil {
		if retry {
			data.ParseStatus = domain.ReviewPending
			data.ParseError = retryDescription(parseErr)
			delay := time.Duration(min(max(row.AttemptCount+1, 1), 15)) * time.Minute
			if fileFailure {
				delay = 2 * time.Second
				if row.SourceFailureCount > 0 {
					delay = 5 * time.Second
				}
			}
			next := finished.Add(delay)
			data.NextActionAt = &next
		} else {
			data.ParsedAt = &finished
			data.ParseStatus = domain.Failed
			data.ParseError = "模型无法解析为有效封闭实体，请检查文件格式、单位或联系平台"
			if recoverable {
				data.ParseError = exhaustedParseDescription
			}
		}
	} else {
		data.ParsedAt = &finished
		if metrics.Estimated {
			data.ParseVersion = geometry.EstimateVersion
		} else if metrics.Fast {
			data.ParseVersion = geometry.Version + "-fast"
		}
		// Keep repair provenance in the private snapshot. Model and order reads
		// decode only the public Metrics fields, preserving their existing contracts.
		encoded, err := json.Marshal(metrics)
		if err != nil {
			return domain.Database(err)
		}
		data.BaseMetrics = string(encoded)
	}
	// Native work can outlast the whole scheduler job. Allow only its version-guarded
	// failure write to finish independently; leave any caller-owned transaction intact.
	recordCtx := ctx
	if parseErr != nil && gdb.TXFromCtx(ctx, dao.Model.DB().GetGroup()) == nil {
		var cancel context.CancelFunc
		recordCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
	}
	result, err = dao.Model.Ctx(recordCtx).Where(do.Model{Id: id, Version: row.Version + 1, ParseStatus: domain.Processing}).Data(data).Update()
	if err != nil {
		return domain.Database(err)
	}
	changed, err = result.RowsAffected()
	if err != nil {
		return domain.Database(err)
	}
	if changed != 1 {
		return domain.Conflict()
	}
	if retry {
		if fileFailure && gdb.TXFromCtx(ctx, dao.Model.DB().GetGroup()) == nil {
			// The persisted retry survives process loss; successful standalone writes also
			// get a precise local wake-up, without retaining caller cancellation or transactions.
			s.enqueueParseAt(ctx, id, *data.NextActionAt)
		}
		return domain.Unavailable(parseErr)
	}
	return nil
}

// retryParse excludes invalid geometry and content mismatches while retaining recoverable owner/worker failures.
func retryParse(err error) bool {
	return err != nil && (bizerr.Is(err, domain.CodeUnavailable) || geometry.IsRuntimeUnavailable(err) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled))
}

// retryDescription keeps safe, actionable categories without exposing local paths, uploaded bytes or worker diagnostics.
func retryDescription(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "模型解析超时或任务中断，将稍后自动重试"
	}
	if geometry.IsRuntimeUnavailable(err) {
		return "模型解析服务暂不可用，将稍后重试；请平台检查解析器环境和配置"
	}
	return "原始模型暂时读取失败，将稍后自动重试；请平台检查文件存储服务"
}

// parseArchived verifies original content before invoking native or OCCT geometry processing.
func (s *serviceImpl) parseArchived(ctx context.Context, row *entity.Model) (geometry.Metrics, error) {
	if !geometry.ValidFormat(row.Extension) {
		return geometry.Metrics{}, domain.Invalid()
	}
	if row.SizeBytes <= 0 || row.SizeBytes > s.config.MaxBytes {
		return geometry.Metrics{}, domain.Unavailable(domain.Conflict())
	}
	readCtx, cancelRead := context.WithTimeout(ctx, s.config.ParseTimeout)
	defer cancelRead()
	source, err := s.storage.Get(readCtx, storagecap.GetInput{Path: row.ArchiveStoragePath})
	if err != nil {
		return geometry.Metrics{}, domain.Unavailable(err)
	}
	if source == nil || !source.Found || source.Body == nil {
		return geometry.Metrics{}, domain.Unavailable(nil)
	}
	// Buffer.ReadFrom needs MinRead spare bytes even at EOF. Keep room for a
	// one-byte overflow probe so neither valid nor oversized streams grow the buffer.
	buf := bytes.NewBuffer(make([]byte, 0, row.SizeBytes+1+bytes.MinRead))
	n, err := buf.ReadFrom(io.LimitReader(source.Body, row.SizeBytes+1))
	closeErr := source.Body.Close()
	if err != nil {
		return geometry.Metrics{}, domain.Unavailable(err)
	}
	if closeErr != nil {
		return geometry.Metrics{}, domain.Unavailable(closeErr)
	}
	if n != row.SizeBytes {
		return geometry.Metrics{}, domain.Unavailable(domain.Conflict())
	}
	data := buf.Bytes()
	hash := sha256.Sum256(data)
	if hex.EncodeToString(hash[:]) != row.Sha256 {
		return geometry.Metrics{}, domain.Unavailable(domain.Conflict())
	}
	if err := readCtx.Err(); err != nil {
		return geometry.Metrics{}, domain.Unavailable(err)
	}
	cancelRead()
	parseCtx, cancelParse := context.WithTimeoutCause(ctx, s.config.ParseTimeout, errFileTimeout)
	defer cancelParse()
	// The SDK call stays synchronous: cancellation can reject a completed result but cannot stop native code.
	// Process retains parsePermit until this call returns, including after the soft deadline has elapsed.
	metrics, err := s.parseGeometry(parseCtx, geometry.Format(row.Extension), data, geometry.Config{
		MaxTriangles: s.config.MaxTriangles,
		StrictSTL:    s.config.StrictSTL,
		StrictCAD:    s.config.StrictCAD,
	})
	if parseCtx.Err() != nil && !errors.Is(context.Cause(parseCtx), errFileTimeout) {
		// A scheduler deadline or cancellation before the file deadline is a platform interruption.
		return geometry.Metrics{}, domain.Unavailable(parseCtx.Err())
	}
	return metrics, err
}

// ProcessPending bounds each batch by count and wall time; cancellation stops before claiming another source.
func (s *serviceImpl) ProcessPending(ctx context.Context, limit int) error {
	if limit < 1 || limit > 50 {
		return domain.Invalid()
	}
	ctx, cancel := context.WithTimeout(ctx, recoveryBatchTimeout)
	defer cancel()
	var rows []*entity.Model
	if err := dao.Model.Ctx(ctx).WhereNotNull("archived_at").WhereIn("parse_status", []domain.Status{domain.ReviewPending, domain.Processing}).WhereIn("extension", []geometry.Format{geometry.STL, geometry.STP, geometry.STEP}).WhereLTE("next_action_at", time.Now().UTC()).OrderAsc("next_action_at").OrderAsc("id").Limit(limit).Scan(&rows); err != nil {
		return domain.Database(err)
	}
	var failures []error
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			failures = append(failures, domain.Unavailable(err))
			break
		}
		if err := s.Process(ctx, row.Id); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
