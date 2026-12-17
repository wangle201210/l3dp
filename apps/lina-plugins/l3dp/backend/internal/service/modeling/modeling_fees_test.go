// This file proves one whole-quote policy read, exact per-piece fees, immutable snapshots and disabled-service rejection.

package modeling

import (
	"context"
	"encoding/json"
	"testing"

	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/pricing"
)

// quotePolicy counts public reads so fee assembly cannot accidentally become a per-line config query.
type quotePolicy struct {
	pricing.Service
	policy pricing.Policy
	reads  int
}

func (p *quotePolicy) GetPublic(context.Context) (pricing.Policy, error) {
	p.reads++
	return p.policy, nil
}

// TestQuoteFeeSnapshot uses actual owned DB model/material rows and one explicit server policy for multiple quote lines.
func TestQuoteFeeSnapshot(t *testing.T) {
	withQuotaModels(t, []int64{10, 20}, func(t *testing.T, ctx context.Context, svc Service, inputs []QuoteItemInput) {
		policy := &quotePolicy{policy: pricing.Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000, Version: 7, StartFeePerPieceFen: 10, ShippingFeeFen: 25, ExpeditedFeeFen: 30, PostProcesses: []pricing.PostProcess{{Code: "polish", Name: "原打磨服务", UnitAmountFen: 40, Enabled: true}}}}
		svc.(*serviceImpl).pricing = policy
		inputs[0].Quantity = 3
		inputs[0].PostProcessCodes = []string{"polish"}
		inputs[1].Quantity = 2
		quote, err := svc.Quote(ctx, inputs, true, "")
		if err != nil || policy.reads != 1 || quote.GoodsAmountFen != 175 || quote.ShippingAmountFen != 25 || quote.RushAmountFen != 30 || quote.TotalAmountFen != 230 || quote.Items[0].UnitAmountFen != 51 || quote.Items[1].UnitAmountFen != 11 {
			t.Fatalf("exact whole-order fees or bounded reads failed: %+v reads=%d err=%+v", quote, policy.reads, err)
		}
		var order orderPricingSnapshot
		if err = json.Unmarshal(quote.PricingSnapshot, &order); err != nil {
			t.Fatal(err)
		}
		if order.PolicyVersion != 7 || !order.Expedited || order.MaterialGoodsAmountFen != 5 || order.StartFeeFen != 50 || order.PostProcessFen != 120 {
			t.Fatalf("fee audit snapshot missing: %+v", order)
		}
		var line pricingSnapshot
		if err = json.Unmarshal(quote.Items[0].PricingSnapshot, &line); err != nil {
			t.Fatal(err)
		}
		if line.MaterialUnitAmountFen != 1 || line.StartFeeFen != 30 || line.PostProcessFen != 120 || len(line.PostProcesses) != 1 || line.PostProcesses[0].Name != "原打磨服务" {
			t.Fatalf("per-line fee audit: %+v", line)
		}
		original := string(quote.PricingSnapshot)
		originalLine := string(quote.Items[0].PricingSnapshot)
		policy.policy.Version = 8
		policy.policy.ShippingFeeFen = 26
		policy.policy.PostProcesses[0].Name = "新打磨服务"
		newQuote, err := svc.Quote(ctx, inputs, false, "")
		if err != nil || newQuote.TotalAmountFen != 201 || newQuote.RushAmountFen != 0 || string(quote.PricingSnapshot) != original || string(quote.Items[0].PricingSnapshot) != originalLine {
			t.Fatalf("repricing mutated original quote: %+v %+v", newQuote, err)
		}
		policy.policy.PostProcesses[0].Enabled = false
		if _, err = svc.Quote(ctx, inputs, true, ""); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("disabled service accepted: %+v", err)
		}
	})
}
