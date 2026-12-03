// Package documents owns bounded private-PDF persistence, platform reads and shared host lock lifetimes.
// It retains only injected runtime services; shipment identity and storage remain authoritative across instances.
package documents

import (
	"io"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/service/logistics"
)

// File is the safe public projection of one private shipment PDF.
type File struct {
	ID        string `json:"id" dc:"面单文件标识，64位小写十六进制；不包含存储路径" eg:"a9f8e7d6c5b4a321a9f8e7d6c5b4a321a9f8e7d6c5b4a321a9f8e7d6c5b4a321"`
	Filename  string `json:"filename" dc:"服务端生成的安全PDF下载文件名" eg:"waybill-12-a9f8e7d6.pdf"`
	SizeBytes int64  `json:"sizeBytes" dc:"PDF字节数，最大5242880字节" eg:"2048"`
	UpdatedAt int64  `json:"updatedAt" dc:"存储更新时间，Unix timestamp in milliseconds；0表示存储未提供时间" eg:"1796266500000"`
}

// Page is one bounded host-storage cursor result with no total-count scan.
type Page struct {
	Items      []File `json:"items" dc:"当前页安全面单元数据，最多100项" eg:"[]"`
	NextCursor string `json:"nextCursor" dc:"下一页不透明游标；空字符串表示没有下一页" eg:""`
}

// Download owns a complete in-memory PDF snapshot, independent of the released storage lock.
type Download struct {
	Body      io.ReadCloser `json:"-" dc:"完整PDF内容读取器；调用方必须关闭" eg:""`
	Filename  string        `json:"filename" dc:"服务端生成的安全PDF下载文件名" eg:"waybill-12-a9f8e7d6.pdf"`
	SizeBytes int64         `json:"sizeBytes" dc:"完整PDF的实际字节数，最大5242880字节" eg:"2048"`
}

// Store shares the runtime's shipment authority, plugin storage and distributed lock without owning independent state.
type Store struct {
	shipments logistics.Service
	storage   storagecap.Service
	lock      lockcap.Service
}

// New binds the exact injected owner services and rejects a partial runtime graph.
func New(shipments logistics.Service, storage storagecap.Service, lock lockcap.Service) (*Store, error) {
	if shipments == nil || storage == nil || lock == nil {
		return nil, gerror.New("waybills require shipment, storage and lock services")
	}
	return &Store{shipments: shipments, storage: storage, lock: lock}, nil
}
