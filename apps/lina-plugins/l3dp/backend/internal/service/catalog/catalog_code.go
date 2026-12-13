// This file defines actionable catalog errors for platform shop management.

package catalog

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"lina-core/pkg/bizerr"
)

// codeShopActiveMembers prevents removal of the only UI for managing active members.
var codeShopActiveMembers = bizerr.MustDefine("L3DP_SHOP_ACTIVE_MEMBERS", "Disable active shop members before deleting the shop", gcode.CodeInvalidOperation)

// codeShopSelfGrant prevents an operator from locking themselves out of both business roles.
var codeShopSelfGrant = bizerr.MustDefine("L3DP_SHOP_SELF_GRANT", "An operator cannot link their own account to a shop", gcode.CodeInvalidOperation)
