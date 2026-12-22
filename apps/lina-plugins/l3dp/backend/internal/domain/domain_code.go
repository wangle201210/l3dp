// This file owns structured errors returned by every plugin-facing business boundary.

package domain

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"lina-core/pkg/bizerr"
)

// Codes are stable identifiers; deployment language resources may translate their fallbacks.
var (
	CodeSessionRevokePending   = bizerr.MustDefine("L3DP_SESSION_REVOKE_PENDING", "Account change saved but session revocation is incomplete", gcode.CodeInvalidOperation)
	CodeInvalid                = bizerr.MustDefine("L3DP_INVALID", "Invalid printing request", gcode.CodeInvalidParameter)
	CodeDenied                 = bizerr.MustDefine("L3DP_DENIED", "Printing resource access denied", gcode.CodeNotAuthorized)
	CodeNotFound               = bizerr.MustDefine("L3DP_NOT_FOUND", "Printing resource not found", gcode.CodeNotFound)
	CodeConflict               = bizerr.MustDefine("L3DP_CONFLICT", "Printing resource has changed or its state forbids this operation", gcode.CodeInvalidOperation)
	CodePaymentChannelConflict = bizerr.MustDefine("L3DP_PAYMENT_CHANNEL_CONFLICT", "This order already has an active payment; continue with its original payment method or check its result", gcode.CodeInvalidOperation)
	CodeStorage                = bizerr.MustDefine("L3DP_DATABASE", "Printing data operation failed", gcode.CodeDbOperationError)
	CodeUnavailable            = bizerr.MustDefine("L3DP_UNAVAILABLE", "Printing integration is not configured or unavailable", gcode.CodeInvalidConfiguration)
	CodeRegistrationRequired   = bizerr.MustDefine("L3DP_REGISTRATION_REQUIRED", "Confirm printing registration before uploading models or ordering", gcode.CodeInvalidOperation)
	CodeModelInUse             = bizerr.MustDefine("L3DP_MODEL_IN_USE", "Model is referenced by an active order or open ticket", gcode.CodeInvalidOperation)
	CodeModelTooSmall          = bizerr.MustDefine("L3DP_MODEL_TOO_SMALL", "Model weight is below quotation precision; check the file units and dimensions", gcode.CodeInvalidParameter)
	CodeModelSourceMissing     = bizerr.MustDefine("L3DP_MODEL_SOURCE_MISSING", "Original model unavailable; upload the same file again or contact support", gcode.CodeInvalidOperation)
	CodeZeroQuote              = bizerr.MustDefine("L3DP_ZERO_QUOTE", "Order total is zero. Check the model and pricing before placing the order", gcode.CodeInvalidParameter)
	CodePreviewTooLarge        = bizerr.MustDefine("L3DP_PREVIEW_TOO_LARGE", "Model exceeds interactive preview resource limits", gcode.CodeInvalidParameter)
	CodePreviewBusy            = bizerr.MustDefine("L3DP_PREVIEW_BUSY", "Model preview is busy; try again shortly", gcode.CodeInvalidOperation)
)

// Invalid reports malformed parameters without exposing internal implementation details.
func Invalid() error { return bizerr.NewCode(CodeInvalid) }

// Denied rejects missing authentication, insufficient permissions and unsupported data ranges.
func Denied() error { return bizerr.NewCode(CodeDenied) }

// NotFound conceals both absent and out-of-scope records.
func NotFound() error { return bizerr.NewCode(CodeNotFound) }

// Conflict rejects stale versions and invalid state transitions.
func Conflict() error { return bizerr.NewCode(CodeConflict) }

// RegistrationRequired distinguishes an authenticated new user from a confirmed printing customer.
func RegistrationRequired() error { return bizerr.NewCode(CodeRegistrationRequired) }

// ModelTooSmall rejects positive source geometry whose weight rounds to zero at the existing quotation precision.
func ModelTooSmall() error { return bizerr.NewCode(CodeModelTooSmall) }

// Database wraps infrastructure failures with a stable public code and preserved cause.
func Database(err error) error { return bizerr.WrapCode(err, CodeStorage) }

// Unavailable reports an integration configuration or remote failure without inventing success.
func Unavailable(err error) error {
	if err == nil {
		return bizerr.NewCode(CodeUnavailable)
	}
	return bizerr.WrapCode(err, CodeUnavailable)
}
