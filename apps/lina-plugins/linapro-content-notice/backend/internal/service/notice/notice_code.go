// This file defines linapro-content-notice business error codes and runtime i18n
// metadata.

package notice

import (
	"github.com/gogf/gf/v2/errors/gcode"

	"lina-core/pkg/bizerr"
)

var (
	// CodeNoticeReadUnauthorized refuses published-content reads without a valid host identity and tenant scope.
	CodeNoticeReadUnauthorized = bizerr.MustDefine(
		"CONTENT_NOTICE_READ_UNAUTHORIZED",
		"Sign in to read published notices",
		gcode.CodeNotAuthorized,
	)
	// CodeNoticePublishedReadFailed preserves database failures behind a stable content-read error.
	CodeNoticePublishedReadFailed = bizerr.MustDefine(
		"CONTENT_NOTICE_PUBLISHED_READ_FAILED",
		"Unable to read published notices",
		gcode.CodeDbOperationError,
	)
	// CodeNoticeNotFound reports that the requested notice record does not exist.
	CodeNoticeNotFound = bizerr.MustDefine(
		"CONTENT_NOTICE_NOT_FOUND",
		"Notice does not exist",
		gcode.CodeNotFound,
	)
	// CodeNoticeDeleteRequired reports that a delete operation received no notice IDs.
	CodeNoticeDeleteRequired = bizerr.MustDefine(
		"CONTENT_NOTICE_DELETE_REQUIRED",
		"Select at least one notice to delete",
		gcode.CodeInvalidParameter,
	)
)
