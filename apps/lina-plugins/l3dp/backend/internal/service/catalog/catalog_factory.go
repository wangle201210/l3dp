// This file recommends compatible factories using immutable order requirements and bounded current-load projections.

package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

const maxFactoryProcesses = 50
const maxSuggestionFactories = 500

// factoryProcessCode accepts stable dictionary machine values, never translated labels.
var factoryProcessCode = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`)

// normalizeFactoryProcesses copies, sorts and de-duplicates supported machine values without mutating caller input.
func normalizeFactoryProcesses(input []string) ([]string, error) {
	if len(input) > maxFactoryProcesses {
		return nil, domain.Invalid()
	}
	codes := make([]string, 0, len(input))
	for _, code := range input {
		if !factoryProcessCode.MatchString(code) {
			return nil, domain.Invalid()
		}
		codes = append(codes, code)
	}
	slices.Sort(codes)
	return slices.Compact(codes), nil
}

// factoryProjection decodes owner-managed configuration without exposing storage-specific JSON strings.
func factoryProjection(row *entity.Factory) (Factory, error) {
	var codes []string
	if err := json.Unmarshal([]byte(row.SupportedProcessCodes), &codes); err != nil {
		return Factory{}, domain.Database(err)
	}
	if codes == nil {
		codes = []string{}
	}
	return Factory{ID: row.Id, FactoryInput: FactoryInput{Code: row.Code, Name: row.Name, ContactName: row.ContactName, ContactPhone: row.ContactPhone, Province: row.Province, City: row.City, District: row.District, Address: row.Address, Status: row.Status, Remark: row.Remark, SupportedProcessCodes: codes, MaxConcurrentOrders: row.MaxConcurrentOrders, Version: row.Version}, CreatedAt: domain.Milli(row.CreatedAt), UpdatedAt: domain.Milli(row.UpdatedAt)}, nil
}

// rankedFactories requires complete process coverage and available configured queue space before stable sorting.
func rankedFactories(required []string, city string, factories []Factory) []FactoryCandidate {
	out := make([]FactoryCandidate, 0, len(factories))
	for _, factory := range factories {
		if factory.Status != string(domain.Active) {
			continue
		}
		compatible := true
		for _, code := range required {
			if !slices.Contains(factory.SupportedProcessCodes, code) {
				compatible = false
				break
			}
		}
		queue := factory.PendingProductionCount + factory.ProducingCount
		if !compatible || (factory.MaxConcurrentOrders > 0 && queue >= int64(factory.MaxConcurrentOrders)) {
			continue
		}
		sameCity := strings.TrimSpace(city) != "" && strings.TrimSpace(city) == strings.TrimSpace(factory.City)
		out = append(out, FactoryCandidate{Factory: factory, SameCity: sameCity, QueueCount: queue})
	}
	slices.SortFunc(out, func(a, b FactoryCandidate) int {
		if a.SameCity != b.SameCity {
			if a.SameCity {
				return -1
			}
			return 1
		}
		if n := cmp.Compare(a.QueueCount, b.QueueCount); n != 0 {
			return n
		}
		return cmp.Compare(a.Factory.ID, b.Factory.ID)
	})
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}

// SuggestFactories uses four fixed queries: order, distinct requirements, bounded factories and one grouped order-load read.
func (s *serviceImpl) SuggestFactories(ctx context.Context, orderID int64) (FactorySuggestions, error) {
	if _, err := s.access.Operator(ctx, "l3dp:orders:read"); err != nil {
		return FactorySuggestions{}, err
	}
	if _, err := s.access.Operator(ctx, "l3dp:factories:read"); err != nil {
		return FactorySuggestions{}, err
	}
	if orderID <= 0 {
		return FactorySuggestions{}, domain.Invalid()
	}
	var order *entity.Order
	if err := dao.Order.Ctx(ctx).Fields(dao.Order.Columns().Id, dao.Order.Columns().Status, dao.Order.Columns().ReviewStatus, dao.Order.Columns().ReceiverSnapshot).Where(do.Order{Id: orderID}).Scan(&order); err != nil {
		return FactorySuggestions{}, domain.Database(err)
	}
	if order == nil {
		return FactorySuggestions{}, domain.NotFound()
	}
	if order.Status != string(domain.PendingProduction) || order.ReviewStatus != string(domain.ReviewApproved) {
		return FactorySuggestions{}, domain.Conflict()
	}
	out := FactorySuggestions{OrderID: orderID, RequiredProcessCodes: []string{}, Candidates: []FactoryCandidate{}}
	var requirements []struct{ Code string }
	if err := dao.OrderItem.Ctx(ctx).Fields("process_code AS code").Where(do.OrderItem{OrderId: orderID}).Group("process_code").OrderAsc("process_code").Limit(101).Scan(&requirements); err != nil {
		return FactorySuggestions{}, domain.Database(err)
	}
	if len(requirements) == 0 || len(requirements) > 100 {
		out.Reason = SuggestionUnknownProcess
		return out, nil
	}
	for _, row := range requirements {
		if strings.TrimSpace(row.Code) == "" {
			out.Reason = SuggestionUnknownProcess
			return out, nil
		}
		out.RequiredProcessCodes = append(out.RequiredProcessCodes, row.Code)
	}
	// One extra row is a bounded overflow sentinel; no candidate load query or ranking runs when the scan exceeds 500.
	var rows []*entity.Factory
	if err := dao.Factory.Ctx(ctx).Where(do.Factory{Status: domain.Active}).OrderAsc(dao.Factory.Columns().Id).Limit(maxSuggestionFactories + 1).Scan(&rows); err != nil {
		return FactorySuggestions{}, domain.Database(err)
	}
	if len(rows) > maxSuggestionFactories {
		out.Reason = SuggestionTooManyFactories
		return out, nil
	}
	factories := make([]Factory, 0, len(rows))
	for _, row := range rows {
		factory, err := factoryProjection(row)
		if err != nil {
			return FactorySuggestions{}, err
		}
		factories = append(factories, factory)
	}
	if err := enrichFactoryLoads(ctx, factories); err != nil {
		return FactorySuggestions{}, err
	}
	var receiver struct {
		City string `json:"city"`
	}
	if err := json.Unmarshal([]byte(order.ReceiverSnapshot), &receiver); err != nil {
		return FactorySuggestions{}, domain.Database(err)
	}
	out.Candidates = rankedFactories(out.RequiredProcessCodes, receiver.City, factories)
	if len(out.Candidates) == 0 {
		out.Reason = SuggestionNoMatch
	}
	return out, nil
}
