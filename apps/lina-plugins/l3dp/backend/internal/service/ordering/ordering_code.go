// This file owns stable caller-visible order errors.

package ordering

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"lina-core/pkg/bizerr"
)

// CodeExportLimit requires narrower filters instead of silently truncating a commercial export.
var CodeExportLimit = bizerr.MustDefine("L3DP_ORDER_EXPORT_LIMIT", "Order export exceeds {limit} rows; narrow the filters", gcode.CodeInvalidParameter)

// CodeAddressChanged asks the buyer to re-confirm the current address before creating an order.
var CodeAddressChanged = bizerr.MustDefine("L3DP_ADDRESS_CHANGED", "Shipping address changed. Confirm the current address before placing the order", gcode.CodeInvalidOperation)
