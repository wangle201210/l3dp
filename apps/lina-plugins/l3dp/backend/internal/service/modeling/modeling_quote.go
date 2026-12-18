// This file calculates exact decimal quotations using two bounded set queries, never client-provided geometry or prices.

package modeling

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
	"lina-plugin-l3dp/backend/internal/service/pricing"
	"maps"
	"math/big"
	"slices"
	"strings"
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
	MinimumMaterialFen    int64  `json:"minimumMaterialFen"`
	VolumeCM3             string `json:"volumeCm3"`
	Density               string `json:"densityGCm3"`
	WeightFactor          string `json:"weightFactor"`
	EstimatedWeightG      string `json:"estimatedWeightG"`
	PricePerGramFen       string `json:"pricePerGramFen"`
	UnitAmountFen         int64  `json:"unitAmountFen"`
	Quantity              int    `json:"quantity"`
	GoodsAmountFen        int64  `json:"goodsAmountFen"`
	Rounding              string `json:"rounding"`
	PolicyVersion         int64  `json:"policyVersion"`
	MaterialUnitAmountFen int64  `json:"materialUnitAmountFen"`
	StartFeeFen           int64  `json:"startFeeFen"`

	PostProcesses []postProcessSnapshot `json:"postProcesses"`
}

// postProcessSnapshot identifies the requested work without repeating an order charge on every item.
type postProcessSnapshot struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	RateBps int64  `json:"rateBps"`
}

// orderPricingSnapshot is a whole-quote audit value produced from one versioned policy read.
type orderPricingSnapshot struct {
	pricing.ShippingSnapshot
	BasePrintingFen        int64                     `json:"basePrintingFen"`
	ExpeditedRateBps       int64                     `json:"expeditedRateBps"`
	PostProcesses          []pricing.SelectedProcess `json:"postProcesses"`
	PolicyVersion          int64                     `json:"policyVersion"`
	Expedited              bool                      `json:"expedited"`
	MaterialGoodsAmountFen int64                     `json:"materialGoodsAmountFen"`
	StartFeeFen            int64                     `json:"startFeeFen"`
	PostProcessFen         int64                     `json:"postProcessFen"`
	ShippingAmountFen      int64                     `json:"shippingAmountFen"`
	RushAmountFen          int64                     `json:"rushAmountFen"`
	GoodsAmountFen         int64                     `json:"goodsAmountFen"`
	TotalAmountFen         int64                     `json:"totalAmountFen"`
}

// Quote keeps live material switching free of storage I/O.
func (s *serviceImpl) Quote(ctx context.Context, inputs []QuoteItemInput, expedited bool, product domain.ShippingProduct) (Quotation, error) {
	return s.quote(ctx, inputs, product, expedited, false)
}

// QuoteForOrder checks availability only on new orders. Original-key retries resolve before this call.
func (s *serviceImpl) QuoteForOrder(ctx context.Context, inputs []QuoteItemInput, expedited bool, product domain.ShippingProduct) (Quotation, error) {
	return s.quote(ctx, inputs, product, expedited, true)
}

// quote permits at most 100 lines, checks ownership in SQL and retains caller order.
func (s *serviceImpl) quote(ctx context.Context, inputs []QuoteItemInput, product domain.ShippingProduct, expedited, checkout bool) (Quotation, error) {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return Quotation{}, err
	}
	if len(inputs) < 1 || len(inputs) > 100 {
		return Quotation{}, domain.Invalid()
	}
	models := make(map[int64]struct{}, len(inputs))
	materials := make(map[int64]struct{}, len(inputs))
	pairs := make(map[[2]int64]struct{}, len(inputs))
	for _, in := range inputs {
		if in.ModelID <= 0 || in.MaterialID <= 0 || in.Quantity < 1 || in.Quantity > 10000 {
			return Quotation{}, domain.Invalid()
		}
		pair := [2]int64{in.ModelID, in.MaterialID}
		if _, duplicate := pairs[pair]; duplicate {
			return Quotation{}, domain.Invalid()
		}
		pairs[pair] = struct{}{}
		models[in.ModelID] = struct{}{}
		materials[in.MaterialID] = struct{}{}
	}
	var modelRows []*entity.Model
	sources := dao.Model.Ctx(ctx).Where(do.Model{CustomerId: cid, ParseStatus: domain.Ready}).WhereNotNull("archived_at").WhereIn("id", slices.Sorted(maps.Keys(models)))
	if checkout {
		sources = sources.OrderAsc("id").LockUpdate()
	}
	if err = sources.Scan(&modelRows); err != nil {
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
		// Report only IDs from this selection. Disabled, deleted and unknown
		// materials are indistinguishable, including across catalog pages.
		for _, row := range materialRows {
			delete(materials, row.Id)
		}
		return Quotation{}, bizerr.NewCode(domain.CodeNotFound, bizerr.P("unavailableMaterialIds", slices.Sorted(maps.Keys(materials))))
	}
	byModel := make(map[int64]*entity.Model, len(modelRows))
	for _, m := range modelRows {
		byModel[m.Id] = m
	}
	byMaterial := make(map[int64]*entity.Material, len(materialRows))
	for _, m := range materialRows {
		byMaterial[m.Id] = m
	}
	policy, err := s.pricing.GetPublic(ctx)
	if err != nil {
		return Quotation{}, err
	}
	out := Quotation{Items: make([]QuoteItem, 0, len(inputs)), SourceSizeBytes: sourceBytes}
	sum := new(big.Int)
	for _, in := range inputs {
		item, err := quoteLine(in, byModel[in.ModelID], byMaterial[in.MaterialID], policy.MinimumMaterialFen)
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
	feeInputs := make([]pricing.LineInput, 0, len(inputs))
	for i, in := range inputs {
		feeInputs = append(feeInputs, pricing.LineInput{EstimatedWeightG: out.Items[i].EstimatedWeightG, Quantity: in.Quantity, PostProcessCodes: in.PostProcessCodes})
	}
	fees, err := pricing.Calculate(policy, pricing.CalculationInput{MaterialGoodsAmountFen: out.GoodsAmountFen, ShippingProduct: product, Lines: feeInputs, Expedited: expedited})
	if err != nil {
		return Quotation{}, err
	}
	result, err := applyFees(out, fees, expedited)
	if err != nil || !checkout {
		return result, err
	}
	if err = s.checkOrderSources(ctx, modelRows); err != nil {
		return Quotation{}, err
	}
	return result, nil
}

// checkOrderSources takes a single bounded metadata snapshot for the already deduplicated owned models.
func (s *serviceImpl) checkOrderSources(ctx context.Context, models []*entity.Model) error {
	paths := make([]string, 0, len(models))
	for _, m := range models {
		paths = append(paths, m.ArchiveStoragePath)
	}
	info, err := s.storage.BatchStat(ctx, storagecap.BatchStatInput{Paths: paths})
	if err != nil || info == nil {
		return domain.Unavailable(err)
	}
	sizes := make(map[string]int64, len(info.Objects))
	for _, obj := range info.Objects {
		if obj != nil {
			sizes[obj.Path] = obj.Size
		}
	}
	for _, m := range models {
		if sizes[m.ArchiveStoragePath] != m.SizeBytes {
			return bizerr.NewCode(domain.CodeModelSourceMissing)
		}
	}
	return nil
}

// applyFees adds per-piece charges to each unit price while keeping freight and expedited order charges outside commission goods.
func applyFees(out Quotation, fees pricing.Calculation, expedited bool) (Quotation, error) {
	if len(out.Items) != len(fees.Lines) {
		return Quotation{}, domain.Invalid()
	}
	materialGoods := out.GoodsAmountFen
	goods := new(big.Int)
	for i := range out.Items {
		item := &out.Items[i]
		line := fees.Lines[i]
		if item.Quantity <= 0 {
			return Quotation{}, domain.Invalid()
		}
		unitFees := big.NewInt(line.StartFeeFen)
		divisor := big.NewInt(int64(item.Quantity))
		if unitFees.Sign() < 0 || new(big.Int).Mod(unitFees, divisor).Sign() != 0 {
			return Quotation{}, domain.Invalid()
		}
		unitFees.Quo(unitFees, divisor)
		unit := new(big.Int).Add(big.NewInt(item.UnitAmountFen), unitFees)
		total := new(big.Int).Mul(unit, big.NewInt(int64(item.Quantity)))
		if !unit.IsInt64() || !total.IsInt64() {
			return Quotation{}, domain.Invalid()
		}
		var snapshot pricingSnapshot
		if err := json.Unmarshal(item.PricingSnapshot, &snapshot); err != nil {
			return Quotation{}, domain.Invalid()
		}
		snapshot.PolicyVersion = fees.PolicyVersion
		snapshot.MaterialUnitAmountFen = item.UnitAmountFen
		snapshot.StartFeeFen = line.StartFeeFen

		snapshot.PostProcesses = make([]postProcessSnapshot, 0, len(fees.PostProcesses))
		for _, process := range fees.PostProcesses {
			snapshot.PostProcesses = append(snapshot.PostProcesses, postProcessSnapshot{Code: process.Code, Name: process.Name, RateBps: process.RateBps})
		}
		item.UnitAmountFen = unit.Int64()
		item.GoodsAmountFen = total.Int64()
		snapshot.UnitAmountFen = item.UnitAmountFen
		snapshot.GoodsAmountFen = item.GoodsAmountFen
		var err error
		item.PricingSnapshot, err = json.Marshal(snapshot)
		if err != nil {
			return Quotation{}, domain.Invalid()
		}
		goods.Add(goods, total)
	}
	if !goods.IsInt64() || goods.Int64() != fees.BasePrintingFen {
		return Quotation{}, domain.Invalid()
	}
	goods.Add(goods, big.NewInt(fees.PostProcessFen))
	if !goods.IsInt64() {
		return Quotation{}, domain.Invalid()
	}
	total := new(big.Int).Add(goods, big.NewInt(fees.ShippingFeeFen))
	total.Add(total, big.NewInt(fees.ExpeditedFeeFen))
	if !total.IsInt64() {
		return Quotation{}, domain.Invalid()
	}
	out.GoodsAmountFen = goods.Int64()
	out.ShippingAmountFen = fees.ShippingFeeFen
	out.RushAmountFen = fees.ExpeditedFeeFen
	out.TotalAmountFen = total.Int64()
	if out.TotalAmountFen == 0 {
		return Quotation{}, bizerr.NewCode(domain.CodeZeroQuote)
	}
	snapshot, err := json.Marshal(orderPricingSnapshot{BasePrintingFen: fees.BasePrintingFen, ExpeditedRateBps: fees.ExpeditedRateBps, PostProcesses: fees.PostProcesses, ShippingSnapshot: fees.Shipping, PolicyVersion: fees.PolicyVersion, Expedited: expedited, MaterialGoodsAmountFen: materialGoods, StartFeeFen: fees.StartFeeFen, PostProcessFen: fees.PostProcessFen, ShippingAmountFen: fees.ShippingFeeFen, RushAmountFen: fees.ExpeditedFeeFen, GoodsAmountFen: out.GoodsAmountFen, TotalAmountFen: out.TotalAmountFen})
	if err != nil {
		return Quotation{}, domain.Invalid()
	}
	out.PricingSnapshot = snapshot
	// Bind the exact ordered line snapshots and policy. Equal totals alone cannot detect
	// a material color, process or post-processing change. Checkout recomputes all values.
	encoded, err := json.Marshal(out)
	if err != nil {
		return Quotation{}, domain.Invalid()
	}
	digest := sha256.Sum256(encoded)
	out.QuoteDigest = hex.EncodeToString(digest[:])
	return out, nil
}

// sourceSizeBytes counts the already-deduplicated SQL model set and checks before addition so oversized metadata cannot overflow.
func sourceSizeBytes(models []*entity.Model) (int64, error) {
	var total int64
	for _, model := range models {
		if model.SizeBytes <= 0 || model.SizeBytes > MaxUploadBytes || model.SizeBytes > MaxSourceBytes-total {
			return 0, domain.Invalid()
		}
		total += model.SizeBytes
	}
	return total, nil
}

// quoteLine rounds single-part weight to6 decimal grams, then computes integer fen with half-up rounding.
func quoteLine(in QuoteItemInput, model *entity.Model, material *entity.Material, minimumMaterialFen int64) (QuoteItem, error) {
	if !geometry.ValidFormat(model.Extension) {
		return QuoteItem{}, domain.Invalid()
	}
	var metrics Metrics
	if err := json.Unmarshal([]byte(model.BaseMetrics), &metrics); err != nil {
		return QuoteItem{}, domain.Database(err)
	}
	// Only a server-produced STL estimate can bypass the closed-solid gate.
	// A later SDK upgrade must not invalidate a previous quote's parser version.
	estimate := model.Extension == string(geometry.STL) && strings.HasPrefix(model.ParseVersion, "volume3d-") && strings.HasSuffix(model.ParseVersion, geometry.EstimateSuffix)
	if metrics.Estimated != estimate || metrics.Watertight == metrics.Estimated || metrics.Unit != "mm" || model.ArchiveStoragePath == "" || model.ArchivedAt == nil {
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
	weightText := exactWeight.FloatString(6)
	if weightText == "0.000000" {
		return QuoteItem{}, domain.ModelTooSmall()
	}
	weight, err := domain.PositiveDecimal(weightText)
	if err != nil {
		return QuoteItem{}, err
	}
	// NUMERIC(16,6) must fit after rounding, including a carry into the eleventh integer digit.
	if weight.Cmp(new(big.Rat).SetInt64(10_000_000_000)) >= 0 {
		return QuoteItem{}, domain.Invalid()
	}
	unit, err := domain.RoundFen(new(big.Rat).Mul(weight, price))
	if err != nil {
		return QuoteItem{}, err
	}
	// Apply the floor to one piece before multiplying by quantity or adding setup.
	unit = max(unit, minimumMaterialFen)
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
	item.PricingSnapshot, err = json.Marshal(pricingSnapshot{MinimumMaterialFen: minimumMaterialFen, VolumeCM3: metrics.VolumeCM3, Density: material.DensityGCm3, WeightFactor: params.WeightFactor, EstimatedWeightG: weightText, PricePerGramFen: material.PricePerGramFen, UnitAmountFen: unit, Quantity: in.Quantity, GoodsAmountFen: item.GoodsAmountFen, Rounding: "half_up_fen"})
	if err != nil {
		return QuoteItem{}, domain.Database(err)
	}
	return item, nil
}
