// This file verifies published-content isolation against PostgreSQL with all schema and fixtures rolled back.

package notice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/tenantcap/tenantspi"
	"lina-plugin-linapro-content-notice/backend/internal/dao"
	"lina-plugin-linapro-content-notice/backend/internal/model/do"
)

// publishedTestContext uses request snapshots rather than a shared fixed tenant.
type publishedTestContext struct{}

func (publishedTestContext) Current(ctx context.Context) bizctxcap.CurrentContext {
	return bizctxcap.CurrentFromContext(ctx)
}

// TestPublishedNoticeIsolation covers late readers, drafts, deletion and tenant bypass without management grants.
func TestPublishedNoticeIsolation(t *testing.T) {
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"
	}
	original := slices.Clone(gdb.GetConfig("default"))
	t.Cleanup(func() {
		if err := gdb.SetConfigGroup("default", original); err != nil {
			t.Error(err)
		}
	})
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}); err != nil {
		t.Fatal(err)
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("notice test source path unavailable")
	}
	schema, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../../manifest/sql/001-linapro-content-notice-schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	biz := publishedTestContext{}
	filter, err := tenantspi.NewPluginTableFilter(biz)
	if err != nil {
		t.Fatal(err)
	}
	svc := New(biz, nil, fakeNoticeTenantService{filter: filter}, nil)
	rollback := gerror.New("rollback published notice schema and fixtures")
	err = dao.Notice.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		if _, err := dao.Notice.DB().Exec(ctx, string(schema)); err != nil {
			return err
		}
		t.Run("published tenant visibility", func(t *testing.T) {
			platform := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 710101, DataScope: 5})
			tenantA := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 710102, TenantID: 710001, DataScope: 5})
			tenantB := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 710103, TenantID: 710002, DataScope: 5})
			before, err := svc.ListPublished(platform, PublishedListInput{PageNum: 1, PageSize: 100})
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]int64, 0, 6)
			for i, values := range [][2]int{{0, noticeStatusPublished}, {0, noticeStatusDraft}, {0, noticeStatusPublished}, {710001, noticeStatusPublished}, {710002, noticeStatusPublished}, {0, noticeStatusPublished}} {
				id, err := dao.Notice.Ctx(ctx).Data(do.Notice{TenantId: values[0], Title: "published-isolation-" + string(rune('a'+i)), Type: noticeTypeAnnouncement, Content: "<p>Published content</p>", FileIds: "file-a,file-b", Status: values[1], Remark: "private management note", CreatedBy: 1, UpdatedBy: 1}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, id)
			}
			if _, err := dao.Notice.Ctx(ctx).Where(do.Notice{Id: ids[5]}).Delete(); err != nil {
				t.Fatal(err)
			}
			page, err := svc.ListPublished(platform, PublishedListInput{PageNum: 1, PageSize: 1})
			if err != nil || page.Total != before.Total+2 || len(page.List) != 1 || page.List[0].Id != ids[2] {
				t.Fatalf("platform published count/page leaked hidden records: %+v %v", page, err)
			}
			page, err = svc.ListPublished(platform, PublishedListInput{PageNum: 2, PageSize: 1})
			if err != nil || len(page.List) != 1 || page.List[0].Id != ids[0] {
				t.Fatalf("published pagination changed: %+v %v", page, err)
			}
			for i, tenantCtx := range []context.Context{tenantA, tenantB} {
				page, err := svc.ListPublished(tenantCtx, PublishedListInput{PageNum: 1, PageSize: 100})
				if err != nil || page.Total != 1 || len(page.List) != 1 || page.List[0].Id != ids[i+3] {
					t.Fatalf("tenant feed isolation failed: %+v %v", page, err)
				}
				if _, err := svc.GetPublished(tenantCtx, ids[0]); !bizerr.Is(err, CodeNoticeNotFound) {
					t.Fatal("tenant read platform content", err)
				}
			}
			for _, id := range []int64{ids[1], ids[3], ids[4], ids[5], 0} {
				if _, err := svc.GetPublished(platform, id); !bizerr.Is(err, CodeNoticeNotFound) {
					t.Fatalf("hidden record %d was distinguishable from missing: %v", id, err)
				}
			}
			lateReader := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 710104, DataScope: 5})
			item, err := svc.GetPublished(lateReader, ids[0])
			if err != nil || item.Id != ids[0] || item.Content != "<p>Published content</p>" || item.FileIds != "file-a,file-b" || item.UpdatedAt == nil {
				t.Fatalf("late reader could not read historical published content: %+v %v", item, err)
			}
			if _, err := svc.ListPublished(ctx, PublishedListInput{}); !bizerr.Is(err, CodeNoticeReadUnauthorized) {
				t.Fatal("anonymous read accepted", err)
			}
			// Administrative bypass remains confined to the selected tenant in this consumer feed.
			bypass := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 710105, TenantID: 710001, PlatformBypass: true})
			if _, err := svc.GetPublished(bypass, ids[4]); !bizerr.Is(err, CodeNoticeNotFound) {
				t.Fatal("administrative bypass broadened published feed", err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("published notice fixture failed: %v", err)
	}
}
