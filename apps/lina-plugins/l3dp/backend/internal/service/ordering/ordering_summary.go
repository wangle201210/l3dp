// This file assembles immutable production summaries in one current-page line query, preserving exact gram totals without N+1 lookups.

package ordering

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"math/big"
	"slices"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// productionSummary holds only current-page transient sets; no separate cache or derived table is created.
type productionSummary struct {
	count                int
	quantity             int64
	weight               *big.Rat
	processes, materials map[string]struct{}
}

// productionSummaries reads only line fields needed for bounded business projections, never private model storage or receiver facts.
func productionSummaries(ctx context.Context, orders []Order) ([]Order, error) {
	if len(orders) == 0 {
		return orders, nil
	}
	ids := make([]int64, 0, len(orders))
	for _, order := range orders {
		ids = append(ids, order.ID)
	}
	var lines []*entity.OrderItem
	if err := dao.OrderItem.Ctx(ctx).Fields("order_id", "quantity", "estimated_weight_g", "process_code", "material_snapshot").WhereIn("order_id", ids).OrderAsc("order_id").OrderAsc("id").Limit(len(ids)*100 + 1).Scan(&lines); err != nil {
		return nil, domain.Database(err)
	}
	if len(lines) > len(ids)*100 {
		return nil, domain.Conflict()
	}
	return summarizeLines(orders, lines)
}

// summarizeLines can reuse already-loaded detail rows so a detail response never re-queries its own immutable lines.
func summarizeLines(orders []Order, lines []*entity.OrderItem) ([]Order, error) {
	byID := make(map[int64]*productionSummary, len(orders))
	for _, order := range orders {
		byID[order.ID] = &productionSummary{weight: new(big.Rat), processes: make(map[string]struct{}), materials: make(map[string]struct{})}
	}
	for _, line := range lines {
		summary := byID[line.OrderId]
		if summary == nil || line.Quantity <= 0 || int64(line.Quantity) > math.MaxInt64-summary.quantity {
			return nil, domain.Conflict()
		}
		weight, err := domain.PositiveDecimal(line.EstimatedWeightG)
		if err != nil {
			return nil, err
		}
		weight.Mul(weight, new(big.Rat).SetInt64(int64(line.Quantity)))
		summary.weight.Add(summary.weight, weight)
		summary.quantity += int64(line.Quantity)
		summary.count++
		if line.ProcessCode != "" {
			summary.processes[line.ProcessCode] = struct{}{}
		}
		var material struct {
			Name string `json:"name"`
		}
		if err = json.Unmarshal([]byte(line.MaterialSnapshot), &material); err != nil {
			return nil, domain.Database(err)
		}
		if material.Name != "" {
			summary.materials[material.Name] = struct{}{}
		}
	}
	for i := range orders {
		summary := byID[orders[i].ID]
		orders[i].ItemCount = summary.count
		orders[i].Quantity = summary.quantity
		orders[i].EstimatedWeightG = summary.weight.FloatString(6)
		orders[i].ProcessCodes = slices.Sorted(maps.Keys(summary.processes))
		orders[i].MaterialNames = slices.Sorted(maps.Keys(summary.materials))
	}
	return orders, nil
}
