// This file validates and atomically replaces the single shared contact document without a business table or local cache.

package accountmanager

import (
	"context"
	"encoding/json"
	"math"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/hostconfigcap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/domain"
)

// Configuration and serialization names belong to this plugin and stay in platform scope.
const (
	managerKey      hostconfigcap.SysConfigKey = "l3dp.account_manager"
	managerLock     string                     = "account-manager"
	readPermission  string                     = "l3dp:account-manager:read"
	writePermission string                     = "l3dp:account-manager:write"
)

var phonePattern = regexp.MustCompile(`^\+?[0-9 ()-]+$`)

// normalize validates contact text without accepting display-name email wrappers, control characters or arbitrary image IDs.
func normalize(in Manager, allowEmpty bool) (Manager, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Position = strings.TrimSpace(in.Position)
	in.Phone = strings.TrimSpace(in.Phone)
	in.Email = strings.TrimSpace(in.Email)
	in.AvatarFileID = strings.TrimSpace(in.AvatarFileID)
	in.QrcodeFileID = strings.TrimSpace(in.QrcodeFileID)
	if in.Version < 0 || utf8.RuneCountInString(in.Name) > 64 || utf8.RuneCountInString(in.Position) > 64 || len(in.Phone) > 32 || len(in.Email) > 254 || (!allowEmpty && in.Name == "") {
		return Manager{}, domain.Invalid()
	}
	for _, text := range []string{in.Name, in.Position, in.Phone, in.Email} {
		for _, r := range text {
			if r < 32 || r == 127 {
				return Manager{}, domain.Invalid()
			}
		}
	}
	if in.Phone != "" {
		digits := 0
		for _, r := range in.Phone {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if !phonePattern.MatchString(in.Phone) || digits < 5 {
			return Manager{}, domain.Invalid()
		}
	}
	if in.Email != "" {
		parsed, err := mail.ParseAddress(in.Email)
		if err != nil || parsed.Address != in.Email {
			return Manager{}, domain.Invalid()
		}
	}
	if (in.QrcodeFileID != "" && !validFileID(in.QrcodeFileID)) || (in.AvatarFileID != "" && !validFileID(in.AvatarFileID)) {
		return Manager{}, domain.Invalid()
	}
	if allowEmpty && in.Name == "" && in != (Manager{}) {
		return Manager{}, domain.Invalid()
	}
	return in, nil
}

// load reads one governed key, permitting only the empty initial value or a fully valid published document.
func (s *serviceImpl) load(ctx context.Context) (Manager, error) {
	rows, err := s.config.BatchGet(ctx, []hostconfigcap.SysConfigKey{managerKey})
	if err != nil {
		return Manager{}, domain.Unavailable(err)
	}
	if rows == nil {
		return Manager{}, domain.Unavailable(nil)
	}
	row := rows.Items[managerKey]
	if row == nil {
		return Manager{}, nil
	}
	if len(row.Value) > 4096 || !strings.HasPrefix(strings.TrimSpace(row.Value), "{") {
		return Manager{}, domain.Unavailable(nil)
	}
	var value Manager
	decoder := json.NewDecoder(strings.NewReader(row.Value))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&value); err != nil || !json.Valid([]byte(row.Value)) {
		return Manager{}, domain.Unavailable(err)
	}
	value, err = normalize(value, true)
	if err != nil {
		return Manager{}, domain.Unavailable(err)
	}
	return value, nil
}

// Get enforces editing visibility even for directly invoked service methods.
func (s *serviceImpl) Get(ctx context.Context) (Manager, error) {
	if _, err := s.access.Operator(ctx, readPermission); err != nil {
		return Manager{}, err
	}
	return s.load(ctx)
}

// Public strips every file/storage identifier before returning a global contact to an ordinary logged-in customer.
func (s *serviceImpl) Public(ctx context.Context) (Contact, error) {
	if _, err := s.access.Customer(ctx); err != nil {
		return Contact{}, err
	}
	m, err := s.load(ctx)
	if err != nil {
		return Contact{}, err
	}
	out := Contact{
		Version: m.Version, Name: m.Name, Position: m.Position,
		HasAvatar: m.AvatarFileID != "", HasQrcode: m.QrcodeFileID != "", Configured: m.Name != "",
	}
	if !m.HidePhone {
		out.Phone = m.Phone
	}
	if !m.HideEmail {
		out.Email = m.Email
	}
	return out, nil
}

// Update serializes a short bounded config write; host SysConfig owns persisted revisions and cross-node cache invalidation.
func (s *serviceImpl) Update(ctx context.Context, in Manager) (Manager, error) {
	if _, err := s.access.Operator(ctx, writePermission); err != nil {
		return Manager{}, err
	}
	in, err := normalize(in, false)
	if err != nil {
		return Manager{}, err
	}
	ticket, err := s.locks.Acquire(ctx, lockcap.AcquireInput{Name: managerLock, Lease: time.Minute})
	if err != nil {
		return Manager{}, domain.Unavailable(err)
	}
	if ticket == nil || !ticket.Acquired || ticket.Ticket == "" {
		return Manager{}, domain.Conflict()
	}
	defer func() {
		if err := s.locks.Release(context.WithoutCancel(ctx), lockcap.ReleaseInput{Name: managerLock, Ticket: ticket.Ticket}); err != nil {
			logger.Warningf(ctx, "l3dp release account manager lock failed: %v", err)
		}
	}()
	writeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	current, err := s.load(writeCtx)
	if err != nil {
		return Manager{}, err
	}
	if current.Version != in.Version || current.Version == math.MaxInt64 {
		return Manager{}, domain.Conflict()
	}
	if in.AvatarFileID != "" && in.AvatarFileID != current.AvatarFileID {
		if _, err = s.readImage(writeCtx, Avatar, in.AvatarFileID); err != nil {
			return Manager{}, err
		}
	}
	if in.QrcodeFileID != "" && in.QrcodeFileID != current.QrcodeFileID {
		if _, err = s.readImage(writeCtx, QRCode, in.QrcodeFileID); err != nil {
			return Manager{}, err
		}
	}
	in.Version++
	raw, err := json.Marshal(in)
	if err != nil {
		return Manager{}, domain.Invalid()
	}
	manageable := false
	if err = s.config.SetValue(writeCtx, managerKey, string(raw), &hostconfigcap.SetSysConfigValueOptions{SystemManageable: &manageable}); err != nil {
		return Manager{}, domain.Unavailable(err)
	}
	return in, nil
}
