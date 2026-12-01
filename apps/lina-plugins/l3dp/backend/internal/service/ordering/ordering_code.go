// This file owns stable caller-visible errors for bounded order downloads.

package ordering

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"lina-core/pkg/bizerr"
)

// CodeExportLimit requires narrower filters instead of silently truncating a commercial export.
var CodeExportLimit = bizerr.MustDefine("L3DP_ORDER_EXPORT_LIMIT", "Order export exceeds {limit} rows; narrow the filters", gcode.CodeInvalidParameter)
