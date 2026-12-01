// This file produces a bounded CSV download from the same authorized immutable order filters and exact monetary snapshots.
// Customer contact data is excluded; untrusted spreadsheet text is escaped against formula execution.

package ordering

import (
	"bytes"
	"context"
	"encoding/csv"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode"

	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// MaxExportOrders is a server-owned fixed cap; matching more orders fails rather than truncating or forcing client pagination.
const MaxExportOrders = 10000

// Export authorizes through the platform export permission and reads at most the fixed cap plus one detection row.
func (s *serviceImpl) Export(ctx context.Context, q Query) (ExportFile, error) {
	if err := validateQuery(q); err != nil {
		return ExportFile{}, err
	}
	m, err := s.scopePermission(ctx, Platform, "l3dp:orders:export")
	if err != nil {
		return ExportFile{}, err
	}
	m = filterOrders(ctx, m, q, true)
	var rows []*entity.Order
	fields := []string{"id", "order_no", "customer_id", "shop_id", "factory_id", "status", "goods_amount_fen", "paid_goods_amount_fen", "shipping_amount_fen", "rush_amount_fen", "total_amount_fen", "paid_amount_fen", "commission_rate_bps", "commission_amount_fen", "created_at", "paid_at", "delivered_at", "completed_at"}
	if err = m.Fields(fields).OrderDesc("id").Limit(MaxExportOrders + 1).Scan(&rows); err != nil {
		return ExportFile{}, domain.Database(err)
	}
	if len(rows) > MaxExportOrders {
		return ExportFile{}, bizerr.NewCode(CodeExportLimit, bizerr.P("limit", MaxExportOrders))
	}
	var output bytes.Buffer
	output.WriteString("\ufeff")
	writer := csv.NewWriter(&output)
	if err = writer.Write([]string{"订单号", "客户ID", "归属商户", "承接工厂", "状态编码", "明细行数", "打印数量", "预计总克重(g)", "成交工艺编码", "成交材料", "商品金额(元)", "商品实付(元)", "运费(元)", "订单应付(元)", "已支付(元)", "分佣基点", "商户佣金(元)", "下单时间(Unix毫秒)", "支付时间(Unix毫秒)", "签收时间(Unix毫秒)", "完成时间(Unix毫秒)", "加急费(元)"}); err != nil {
		return ExportFile{}, domain.Unavailable(err)
	}
	for start := 0; start < len(rows); start += 200 {
		if ctx.Err() != nil {
			return ExportFile{}, domain.Unavailable(ctx.Err())
		}
		batch := make([]Order, 0, min(200, len(rows)-start))
		for _, row := range rows[start:min(start+200, len(rows))] {
			batch = append(batch, project(row, Merchant))
		}
		batch, err = names(ctx, batch)
		if err != nil {
			return ExportFile{}, err
		}
		batch, err = productionSummaries(ctx, batch)
		if err != nil {
			return ExportFile{}, err
		}
		for _, order := range batch {
			if err = writer.Write(exportRow(order)); err != nil {
				return ExportFile{}, domain.Unavailable(err)
			}
		}
	}
	writer.Flush()
	if err = writer.Error(); err != nil {
		return ExportFile{}, domain.Unavailable(err)
	}
	return ExportFile{Filename: "printing-orders-" + time.Now().UTC().Format("20060102-150405") + ".csv", ContentType: "text/csv; charset=utf-8", Bytes: output.Bytes()}, nil
}

// exportRow formats only server-owned integer-fen amounts and explicit millisecond timestamps; every textual field is spreadsheet-safe.
func exportRow(o Order) []string {
	return []string{csvText(o.OrderNo), strconv.FormatInt(o.CustomerID, 10), csvText(o.ShopName), csvText(o.FactoryName), csvText(o.Status), strconv.Itoa(o.ItemCount), strconv.FormatInt(o.Quantity, 10), o.EstimatedWeightG, csvText(strings.Join(o.ProcessCodes, " / ")), csvText(strings.Join(o.MaterialNames, " / ")), yuan(o.GoodsAmountFen), yuan(o.PaidGoodsAmountFen), yuan(o.ShippingAmountFen), yuan(o.TotalAmountFen), yuan(o.PaidAmountFen), strconv.Itoa(o.CommissionRateBps), yuan(o.CommissionAmountFen), strconv.FormatInt(o.CreatedAt, 10), strconv.FormatInt(o.PaidAt, 10), strconv.FormatInt(o.DeliveredAt, 10), strconv.FormatInt(o.CompletedAt, 10), yuan(o.RushAmountFen)}
}

// csvText prevents leading whitespace/control characters from hiding a spreadsheet formula prefix.
func csvText(value string) string {
	trimmed := strings.TrimLeftFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) })
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

// yuan converts the full signed int64 range to exact two-decimal currency without float arithmetic or overflow on MinInt64.
func yuan(fen int64) string {
	n := big.NewInt(fen)
	sign := ""
	if n.Sign() < 0 {
		sign = "-"
		n.Abs(n)
	}
	whole, remainder := new(big.Int), new(big.Int)
	whole.QuoRem(n, big.NewInt(100), remainder)
	fraction := remainder.String()
	if len(fraction) < 2 {
		fraction = "0" + fraction
	}
	return sign + whole.String() + "." + fraction
}
