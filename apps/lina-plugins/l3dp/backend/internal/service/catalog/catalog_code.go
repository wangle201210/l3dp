// This file defines actionable catalog errors for platform shop management.

package catalog

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"lina-core/pkg/bizerr"
)

// codeShopActiveMembers prevents removal of the only UI for managing active members.
var codeShopActiveMembers = bizerr.MustDefine("L3DP_SHOP_ACTIVE_MEMBERS", "Disable active shop members before deleting the shop", gcode.CodeInvalidOperation)
