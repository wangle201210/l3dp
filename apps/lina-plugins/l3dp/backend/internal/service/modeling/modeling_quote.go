// This file calculates exact decimal quotations using two bounded set queries, never client-provided geometry or prices.

package modeling

import (
	"context"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"maps"
	"math/big"
	"slices"
)

// materialSnapshot is a domain-owned immutable commercial projection, not a generated entity.
type materialSnapshot struct {
	ID              int64  `json:"id"`
	Code            string `json:"code"`
	Name            string `json:"name"`
	ProcessCode     string `json:"processCode"`
	Color           string `json:"color"`
	ImageFileID     string `json:"imageFileId"`
	Density         string `json:"densityGCm3"`
	PricePerGramFen string `json:"pricePerGramFen"`
	WeightFactor    string `json:"weightFactor"`
	Version         int    `json:"version"`
}
type printSpec struct {
	SchemaVersion int     `json:"schemaVersion"`
	ModelID       int64   `json:"modelId"`
	SHA256        string  `json:"sha256"`
	ParseVersion  string  `json:"parseVersion"`
	Metrics       Metrics `json:"metrics"`
}
type pricingSnapshot struct {
	VolumeCM3        string `json:"volumeCm3"`
	Density          string `json:"densityGCm3"`
	WeightFactor     string `json:"weightFactor"`
	EstimatedWeightG string `json:"estimatedWeightG"`
	PricePerGramFen  string `json:"pricePerGramFen"`
	UnitAmountFen    int64  `json:"unitAmountFen"`
	Quantity         int    `json:"quantity"`
	GoodsAmountFen   int64  `json:"goodsAmountFen"`
	Rounding         string `json:"rounding"`
}

// Quote permits at most100 selected lines, validates all ownership in SQL and retains caller order in its response.
func (s *serviceImpl) Quote(ctx context.Context, inputs []QuoteItemInput) (Quotation, error) {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return Quotation{}, err
	}
	if len(inputs) < 1 || len(inputs) > 100 {
		return Quotation{}, domain.Invalid()
	}
	models := make(map[int64]struct{}, len(inputs))
	materials := make(map[int64]struct{}, len(inputs))
	for _, in := range inputs {
		if in.ModelID <= 0 || in.MaterialID <= 0 || in.Quantity < 1 || in.Quantity > 10000 {
			return Quotation{}, domain.Invalid()
		}
		models[in.ModelID] = struct{}{}
		materials[in.MaterialID] = struct{}{}
	}
	var modelRows []*entity.Model
	if err = dao.Model.Ctx(ctx).Where(do.Model{CustomerId: cid, ParseStatus: domain.Ready}).WhereIn("id", slices.Sorted(maps.Keys(models))).Scan(&modelRows); err != nil {
		return Quotation{}, domain.Database(err)
	}
	if len(modelRows) != len(models) {
		return Quotation{}, domain.NotFound()
	}
	sourceBytes, err := sourceSizeBytes(modelRows)
	if err != nil {
		return Quotation{}, err
	}
	var materialRows []*entity.Material
	if err = dao.Material.Ctx(ctx).Where(do.Material{Status: domain.Active}).WhereIn("id", slices.Sorted(maps.Keys(materials))).Scan(&materialRows); err != nil {
		return Quotation{}, domain.Database(err)
	}
	if len(materialRows) != len(materials) {
		return Quotation{}, domain.NotFound()
	}
	byModel := make(map[int64]*entity.Model, len(modelRows))
	for _, m := range modelRows {
		byModel[m.Id] = m
	}
	byMaterial := make(map[int64]*entity.Material, len(materialRows))
	for _, m := range materialRows {
		byMaterial[m.Id] = m
	}
	out := Quotation{Items: make([]QuoteItem, 0, len(inputs)), SourceSizeBytes: sourceBytes}
	sum := new(big.Int)
	for _, in := range inputs {
		item, err := quoteLine(in, byModel[in.ModelID], byMaterial[in.MaterialID])
		if err != nil {
			return Quotation{}, err
		}
		out.Items = append(out.Items, item)
		sum.Add(sum, big.NewInt(item.GoodsAmountFen))
		if !sum.IsInt64() {
			return Quotation{}, domain.Invalid()
		}
	}
	out.GoodsAmountFen = sum.Int64()
	return out, nil
}

// sourceSizeBytes counts the already-deduplicated SQL model set and checks before addition so oversized metadata cannot overflow.
func sourceSizeBytes(models []*entity.Model) (int64, error) {
	var total int64
	for _, model := range models {
		if model.SizeBytes <= 0 || model.SizeBytes > MaxSourceBytes-total {
			return 0, domain.Invalid()
		}
		total += model.SizeBytes
	}
	return total, nil
}

// quoteLine rounds single-part weight to6 decimal grams, then computes integer fen with half-up rounding.
func quoteLine(in QuoteItemInput, model *entity.Model, material *entity.Material) (QuoteItem, error) {
	var metrics Metrics
	if err := json.Unmarshal([]byte(model.BaseMetrics), &metrics); err != nil {
		return QuoteItem{}, domain.Database(err)
	}
	if !metrics.Watertight || metrics.Unit != "mm" || model.ArchiveStoragePath == "" || model.ArchivedAt == nil {
		return QuoteItem{}, domain.Conflict()
	}
	volume, err := domain.PositiveDecimal(metrics.VolumeCM3)
	if err != nil {
		return QuoteItem{}, err
	}
	density, err := domain.PositiveDecimal(material.DensityGCm3)
	if err != nil {
		return QuoteItem{}, err
	}
	price, err := domain.PositiveDecimal(material.PricePerGramFen)
	if err != nil {
		return QuoteItem{}, err
	}
	var params struct {
		WeightFactor string `json:"weightFactor"`
	}
	if err = json.Unmarshal([]byte(material.PricingParams), &params); err != nil {
		return QuoteItem{}, domain.Database(err)
	}
	if params.WeightFactor == "" {
		params.WeightFactor = "1"
	}
	factor, err := domain.PositiveDecimal(params.WeightFactor)
	if err != nil {
		return QuoteItem{}, err
	}
	exactWeight := new(big.Rat).Mul(volume, density)
	exactWeight.Mul(exactWeight, factor)
	if exactWeight.Cmp(new(big.Rat).SetInt64(10000000000)) >= 0 {
		return QuoteItem{}, domain.Invalid()
	}
	weightText := exactWeight.FloatString(6)
	weight, err := domain.PositiveDecimal(weightText)
	if err != nil {
		return QuoteItem{}, err
	}
	unit, err := domain.RoundFen(new(big.Rat).Mul(weight, price))
	if err != nil {
		return QuoteItem{}, err
	}
	total := new(big.Int).Mul(big.NewInt(unit), big.NewInt(int64(in.Quantity)))
	if !total.IsInt64() {
		return QuoteItem{}, domain.Invalid()
	}
	item := QuoteItem{ModelID: in.ModelID, MaterialID: in.MaterialID, Quantity: in.Quantity, EstimatedWeightG: weightText, UnitAmountFen: unit, GoodsAmountFen: total.Int64()}
	item.MaterialSnapshot, err = json.Marshal(materialSnapshot{ID: material.Id, Code: material.Code, Name: material.Name, ProcessCode: material.ProcessCode, Color: material.Color, ImageFileID: material.ImageFileId, Density: material.DensityGCm3, PricePerGramFen: material.PricePerGramFen, WeightFactor: params.WeightFactor, Version: material.Version})
	if err != nil {
		return QuoteItem{}, domain.Database(err)
	}
	item.PrintSpec, err = json.Marshal(printSpec{SchemaVersion: 1, ModelID: model.Id, SHA256: model.Sha256, ParseVersion: model.ParseVersion, Metrics: metrics})
	if err != nil {
		return QuoteItem{}, domain.Database(err)
	}
	item.PricingSnapshot, err = json.Marshal(pricingSnapshot{VolumeCM3: metrics.VolumeCM3, Density: material.DensityGCm3, WeightFactor: params.WeightFactor, EstimatedWeightG: weightText, PricePerGramFen: material.PricePerGramFen, UnitAmountFen: unit, Quantity: in.Quantity, GoodsAmountFen: item.GoodsAmountFen, Rounding: "half_up_fen"})
	if err != nil {
		return QuoteItem{}, domain.Database(err)
	}
	return item, nil
}
