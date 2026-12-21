// Package accountmanager publishes one platform-wide contact card using official configuration, file, storage and lock owners.
package accountmanager

import (
	"context"
	"io"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/hostconfigcap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// MaxImageBytes is the actual-byte limit for a contact avatar or QR bitmap, separate from model upload limits.
const MaxImageBytes int64 = 5 * 1024 * 1024

// ImageKind is selected by the fixed route, never by a request file ID or path.
type ImageKind string

// Avatar and QRCode have separate storage namespaces and cannot share candidate IDs.
const (
	Avatar ImageKind = "avatar"
	QRCode ImageKind = "qrcode"
)

// Manager is the complete versioned platform editing document; no storage path or private account is exposed.
type Manager struct {
	Version      int64  `json:"version" dc:"条件更新版本；初始0，保存后加1，必须提交读取值" eg:"0"`
	Name         string `json:"name" dc:"客户经理姓名，保存时必填，最多64字符；未配置时为空" eg:"客户经理"`
	Position     string `json:"position" dc:"岗位，可空，最多64字符" eg:"客户服务"`
	Phone        string `json:"phone" dc:"手机或联系电话，可空，最多32字符，仅数字、加号、空格和括号连字符，至少5位数字" eg:"13800000000"`
	Email        string `json:"email" dc:"联系邮箱，可空，最多254字符，不接受显示名称包装" eg:"manager@example.com"`
	HidePhone    bool   `json:"hidePhone" dc:"是否对客户隐藏联系电话，默认否，隐藏时保留后台号码" eg:"false"`
	HideEmail    bool   `json:"hideEmail" dc:"是否对客户隐藏邮箱，默认否，隐藏时保留后台邮箱" eg:"true"`
	AvatarFileID string `json:"avatarFileId" dc:"专用头像上传返回的官方文件标识；空字符串移除已发布头像" eg:"124"`
	QrcodeFileID string `json:"qrcodeFileId" dc:"专用二维码上传返回的官方文件标识；空字符串清除已发布图片" eg:"123"`
}

// Contact is the ordinary customer's publication, with only contact fields and image availability.
type Contact struct {
	Version    int64  `json:"version" dc:"当前联系卡版本，初始为0，可用于客户端请求代次识别" eg:"1"`
	Name       string `json:"name" dc:"已发布姓名；未配置时为空" eg:"客户经理"`
	Position   string `json:"position" dc:"已发布岗位，可空" eg:"客户服务"`
	Phone      string `json:"phone,omitempty" dc:"已发布联系电话，隐藏或未填写时省略" eg:"13800000000"`
	Email      string `json:"email,omitempty" dc:"已发布邮箱，隐藏或未填写时省略" eg:"manager@example.com"`
	HasAvatar  bool   `json:"hasAvatar" dc:"当前发布配置是否包含头像，图片须通过固定客户接口读取" eg:"true"`
	HasQrcode  bool   `json:"hasQrcode" dc:"当前发布配置是否包含二维码；图片须通过固定客户接口读取" eg:"true"`
	Configured bool   `json:"configured" dc:"是否已保存客户经理姓名；false表示尚未配置" eg:"true"`
}

// Image holds verified raster bytes for a fixed publication endpoint, never a caller-selected file URL.
type Image struct {
	Bytes       []byte
	ContentType string
}

// Service keeps contact editing and customer publication behind separate plugin-owned identity boundaries.
type Service interface {
	// Get requires platform read permission and returns a zero document when never configured.
	Get(context.Context) (Manager, error)
	// Update requires platform write permission, validates the whole document and rejects stale versions.
	Update(context.Context, Manager) (Manager, error)
	// Public allows a logged-in ordinary customer without printing registration and exposes no internal image reference.
	Public(context.Context) (Contact, error)
	// Upload requires platform write permission and archives one verified raster through official file/storage owners.
	Upload(context.Context, ImageKind, string, io.Reader, int64) (string, error)
	// PublishedImage returns only the currently saved avatar or QR code and rejects unset images.
	// Platform requires read permission, customer requires an ordinary identity.
	PublishedImage(ctx context.Context, kind ImageKind, platform bool) (Image, error)
}

// serviceImpl holds the startup-shared official backends and intentionally has no node-local policy/image cache.
type serviceImpl struct {
	access  access.Service
	config  hostconfigcap.SysConfigService
	locks   lockcap.Service
	files   filecap.Service
	storage storagecap.Service
}

var _ Service = (*serviceImpl)(nil)

// New requires explicit official owners; business policy is stored in one SysConfig JSON value.
func New(a access.Service, h hostconfigcap.Service, l lockcap.Service, f filecap.Service, s storagecap.Service) (Service, error) {
	if a == nil || h == nil || h.SysConfig() == nil || l == nil || f == nil || s == nil {
		return nil, gerror.New("account manager requires access, sys_config, lock, files and storage")
	}
	return &serviceImpl{access: a, config: h.SysConfig(), locks: l, files: f, storage: s}, nil
}
