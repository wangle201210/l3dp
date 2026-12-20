// Package support owns customer conversations, after-sales handling and immutable customer review content.
package support

import (
	"context"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/domain"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
)

// TicketStatus identifies a business workflow state rather than a translated label.
type TicketStatus string

// Kind distinguishes a general consultation from an order-related after-sales case.
type Kind string

// Visibility controls platform moderation without editing the customer's review.
type Visibility string

// Support machine values match the plugin-owned dictionaries and database constraints.
const (
	Open            TicketStatus = "open"
	Processing      TicketStatus = "processing"
	Resolved        TicketStatus = "resolved"
	Closed          TicketStatus = "closed"
	Consultation    Kind         = "consultation"
	AfterSale       Kind         = "after_sale"
	Visible         Visibility   = "visible"
	Hidden          Visibility   = "hidden"
	ReadPermission               = "l3dp:support:read"
	WritePermission              = "l3dp:support:write"
)

// Service exposes only scoped support operations; it never creates returns or refunds.
type Service interface {
	// CustomerTickets lists only the current customer's cases, bounded by page size.
	CustomerTickets(ctx context.Context, query Query) (Page[Ticket], error)
	// PlatformTickets requires platform read permission before applying database-side filters.
	PlatformTickets(ctx context.Context, query Query) (Page[Ticket], error)
	// UnreadTicket checks platform read access and returns the newest unread ticket, or zero IDs when none remain. PageSize 1–100 also returns the filtered page in global unread order. Zero omits the page.
	UnreadTicket(ctx context.Context, q Query) (AttentionSummary, error)
	// MarkTicketRead advances only the authorized operator's position. A missing ticket or foreign/non-customer message is rejected.
	MarkTicketRead(ctx context.Context, ticketID, messageID int64) error
	// Create atomically creates a customer-owned ticket and first message. Replays return its ID, changed payloads conflict.
	Create(ctx context.Context, input CreateInput) (int64, error)
	// CustomerTicket returns one owned ticket and its latest bounded message page; inaccessible IDs report not found.
	CustomerTicket(ctx context.Context, id int64) (Detail, error)
	// PlatformTicket requires support read access and includes a reprint revision only with order read access.
	PlatformTicket(ctx context.Context, id int64) (Detail, error)
	// CustomerMessages reads an older owned conversation page before a message ID; zero starts at the latest page.
	CustomerMessages(ctx context.Context, id, beforeID int64, limit int) (MessagePage, error)
	// PlatformMessages reads an older authorized conversation page without per-message host queries.
	PlatformMessages(ctx context.Context, id, beforeID int64, limit int) (MessagePage, error)
	// CustomerSend appends an idempotent message to an owned, nonclosed ticket and requires nonblank text.
	CustomerSend(ctx context.Context, id int64, input MessageInput) (int64, error)
	// PlatformSend appends an authorized operator message, preserving all customer-authored messages.
	PlatformSend(ctx context.Context, id int64, input MessageInput) (int64, error)
	// Update handles assignment and workflow changes under a ticket row lock; assigned users are host-visible.
	Update(ctx context.Context, id int64, input UpdateInput) error
	// Decide validates the current ticket token, order and operator scope. It never triggers a refund.
	Decide(ctx context.Context, ticketID int64, decision Decision) error
	// Review creates one immutable customer review only for an owned completed order; identical retries return its ID.
	Review(ctx context.Context, orderID int64, input ReviewInput) (int64, error)
	// Reviews returns a bounded platform review page with optional customer, order and visibility filters.
	Reviews(ctx context.Context, query ReviewQuery) (Page[Review], error)
	// Moderate changes only reply or visibility after platform authorization and rejects stale list tokens.
	Moderate(ctx context.Context, id int64, input ModerateInput) error
}

// serviceImpl reuses startup-owned identity, user visibility and transactional order activity.
type serviceImpl struct {
	access   access.Service
	users    usercap.Service
	activity orderactivity.Service
}

var _ Service = (*serviceImpl)(nil)

// New requires official users, the plugin identity boundary and the shared order-activity owner.
func New(a access.Service, users usercap.Service, activity orderactivity.Service) (Service, error) {
	if a == nil || users == nil || activity == nil {
		return nil, gerror.New("support requires access, official users and order activity")
	}
	return &serviceImpl{access: a, users: users, activity: activity}, nil
}

// Query defines bounded, indexed ticket filtering; customer IDs are used only by the platform method.
type Query struct {
	Page       int
	PageSize   int
	Keyword    string
	Status     TicketStatus
	Kind       Kind
	CustomerID int64
	OrderID    int64
	// OrderNo is an exact commercial order-number filter for platform lists; empty means no filter.
	OrderNo    string
	AssignedTo string
}

// Page returns a complete bounded list without exposing persistence models.
type Page[T any] struct {
	Items []T `json:"items" dc:"当前页记录" eg:"[]"`
	Total int `json:"total" dc:"筛选范围内总数" eg:"1"`
}

// CreateInput creates a consultation or an owned-order after-sales case with its first message.
type CreateInput struct {
	AfterSaleType  domain.AfterSaleType `json:"afterSaleType" dc:"仅受损件申请填写，reprint免费补印，省略为普通沟通" eg:"reprint"`
	AfterSaleItems []ClaimLine          `json:"afterSaleItems" dc:"受损的本人订单明细及数量，最多100项，普通沟通省略" eg:"[]"`
	OrderID        int64                `json:"orderId" dc:"关联的本人订单，咨询可为0，售后必须提供" eg:"1"`
	Kind           Kind                 `json:"kind" dc:"consultation咨询、after_sale售后" eg:"consultation"`
	Title          string               `json:"title" dc:"问题标题，1至128字符" eg:"打印材料咨询"`
	MessageInput
}

// MessageInput requires text and an idempotency key scoped by its real sender; this phase accepts no attachments.
type MessageInput struct {
	Content          string `json:"content" v:"required|length:1,10000" dc:"消息正文，必填且不能全为空白，最多10000字符；本期只支持纯文字" eg:"请问这种模型适合什么材料？"`
	ClientMessageKey string `json:"clientMessageKey" dc:"发送方本次消息的稳定幂等键，1至64字符" eg:"message-20261130-1"`
}

// UpdateInput edits ticket workflow and assignment; zero-value pointers preserve existing fields.
type UpdateInput struct {
	EditToken  string        `json:"editToken" v:"required|length:64,64" dc:"平台工单详情读取的编辑令牌；版本冲突时须重新读取并核对草稿" eg:"20ce0e1189af45f85f64bdd2f0864caab0697cc4456160d1961ac52cb7d30dd8"`
	Status     *TicketStatus `json:"status" dc:"open待处理、processing处理中、resolved已解决、closed已关闭；省略不变" eg:"processing"`
	AssignedTo *string       `json:"assignedTo" dc:"宿主可见的客服用户域标识，空字符串解除指派，省略不变" eg:"1"`
	Resolution *string       `json:"resolution" dc:"处理结果，最多10000字符；解决或关闭时不能为空；不执行退款或退货" eg:"已说明材料差异"`
}

// Attention identifies one latest customer message without exposing conversation content.
type Attention struct {
	TicketID  int64 `json:"ticketId" dc:"有未读客户消息的工单主键，全部已读为0" eg:"1"`
	MessageID int64 `json:"messageId" dc:"最新未读客户消息主键，全部已读为0" eg:"2"`
}

// AttentionSummary pairs the global navigation dot with a bounded snapshot for the visible page.
type AttentionSummary struct {
	Attention
	PageIDs []int64         `json:"pageIds" dc:"筛选后按未读优先排序的当前页工单编号，未请求分页时为空" eg:"[14,12]"`
	Total   int             `json:"total" dc:"筛选后工单总数，未请求分页时为0" eg:"12"`
	Unread  map[int64]int64 `json:"unread" dc:"当前页未读工单主键到最新客户消息主键的映射，已读或不存在的工单不返回，未请求页数据时为空" eg:"{}"`
}

// Ticket is a business projection with Unix millisecond timestamps.
type Ticket struct {
	ReprintShipmentRevision string `json:"reprintShipmentRevision,omitempty" dc:"仅补印工单详情返回，最新运单或物流状态变化时更新。未预约或无订单读取权限时省略" eg:"91:picked_up"`

	AfterSaleType   domain.AfterSaleType  `json:"afterSaleType,omitempty" dc:"reprint免费补印，普通沟通省略" eg:"reprint"`
	AfterSaleState  domain.AfterSaleState `json:"afterSaleState,omitempty" dc:"pending待审核、approved已通过、ready补寄中、done已签收、stopped异常关闭、rejected已驳回，普通沟通省略" eg:"pending"`
	AfterSaleItems  json.RawMessage       `json:"afterSaleItems,omitempty" dc:"受损件明细，含原订单行、文件名、材料、数量" eg:"[]"`
	UnreadMessageID int64                 `json:"unreadMessageId,omitempty" dc:"仅平台返回当前账号未读的最新客户消息主键，已读时省略" eg:"2"`
	ID              int64                 `json:"id" dc:"工单主键" eg:"1"`
	TicketNo        string                `json:"ticketNo" dc:"工单业务号" eg:"TABCDE"`
	CustomerID      int64                 `json:"customerId" dc:"所属客户主键" eg:"1"`
	OrderID         int64                 `json:"orderId" dc:"关联订单，0表示普通咨询未关联订单" eg:"1"`
	OrderNo         string                `json:"orderNo" dc:"关联订单业务单号，未关联订单时为空" eg:"O20261130001"`
	Kind            Kind                  `json:"kind" dc:"consultation咨询、after_sale售后" eg:"consultation"`
	Title           string                `json:"title" dc:"问题标题" eg:"材料咨询"`
	Status          TicketStatus          `json:"status" dc:"open、processing、resolved、closed" eg:"open"`
	AssignedTo      string                `json:"assignedTo,omitempty" dc:"仅平台返回受理客服的宿主用户域标识，客户响应省略" eg:"1"`
	Resolution      string                `json:"resolution" dc:"客服处理方案和结果" eg:"已完成沟通"`
	ResolvedAt      int64                 `json:"resolvedAt" dc:"解决时刻，Unix timestamp in milliseconds，未解决为0" eg:"1796039375000"`
	ClosedAt        int64                 `json:"closedAt" dc:"关闭时刻，Unix timestamp in milliseconds，未关闭为0" eg:"1796039375000"`
	CreatedAt       int64                 `json:"createdAt" dc:"创建时刻，Unix timestamp in milliseconds" eg:"1796039375000"`
	UpdatedAt       int64                 `json:"updatedAt" dc:"更新时刻，Unix timestamp in milliseconds" eg:"1796039375000"`
}

// Message projects text and its true sender; historical attachment columns are neither exposed nor modified.
type Message struct {
	ID         int64  `json:"id" dc:"消息主键" eg:"1"`
	TicketID   int64  `json:"ticketId" dc:"工单主键" eg:"1"`
	SenderType string `json:"senderType" dc:"customer客户、operator客服、system系统" eg:"customer"`
	CustomerID int64  `json:"customerId" dc:"客户发送者主键，其他主体为0" eg:"1"`
	OperatorID string `json:"operatorId,omitempty" dc:"仅平台返回客服发送者宿主用户域标识，客户响应省略" eg:"1"`
	Content    string `json:"content" dc:"消息正文" eg:"已收到您的咨询"`
	CreatedAt  int64  `json:"createdAt" dc:"发送时刻，Unix timestamp in milliseconds" eg:"1796039375000"`
}

// MessagePage returns newest-first messages and a cursor for the next older page.
type MessagePage struct {
	Messages     []Message `json:"messages" dc:"按消息ID倒序排列的消息，最多100条" eg:"[]"`
	NextBeforeID int64     `json:"nextBeforeId" dc:"加载更早消息时使用的beforeId，无更多消息为0" eg:"100"`
}

// Detail provides a ticket and its first 50-message page in a fixed number of queries.
type Detail struct {
	FirstUnreadMessageID int64  `json:"firstUnreadMessageId,omitempty" dc:"仅平台详情返回，当前账号最早未读的客户消息主键，已读时省略" eg:"2"`
	Ticket               Ticket `json:"ticket" dc:"工单业务详情" eg:"{}"`
	EditToken            string `json:"editToken,omitempty" dc:"仅平台详情返回；提交处理结果时原样传回" eg:"20ce0e1189af45f85f64bdd2f0864caab0697cc4456160d1961ac52cb7d30dd8"`
	MessagePage
}

// ReviewInput supplies the immutable customer score and original content.
type ReviewInput struct {
	Score   int    `json:"score" dc:"评分，1至5" eg:"5"`
	Content string `json:"content" dc:"原始评价，最多2000字符" eg:"打印效果很好"`
}

// ReviewQuery bounds platform review filtering.
type ReviewQuery struct {
	Page       int
	PageSize   int
	OrderNo    string
	CustomerID int64
	Visibility Visibility
}

// ModerateInput deliberately excludes customer-authored fields.
type ModerateInput struct {
	EditToken  string      `json:"editToken" v:"required|length:64,64" dc:"评价列表读取的编辑令牌，提交时原样传回，版本冲突后须核对最新评价" eg:"20ce0e1189af45f85f64bdd2f0864caab0697cc4456160d1961ac52cb7d30dd8"`
	Visibility *Visibility `json:"visibility" dc:"visible展示、hidden隐藏，省略不变" eg:"visible"`
	Reply      *string     `json:"reply" dc:"平台回复，最多2000字符；空字符串清空回复，省略不变" eg:"感谢您的反馈"`
}

// Review is the bounded platform projection preserving the original author and content.
type Review struct {
	EditToken  string     `json:"editToken" dc:"当前评价的编辑令牌，回复或隐藏时原样传回" eg:"20ce0e1189af45f85f64bdd2f0864caab0697cc4456160d1961ac52cb7d30dd8"`
	ID         int64      `json:"id" dc:"评价主键" eg:"1"`
	OrderID    int64      `json:"orderId" dc:"已完成订单主键" eg:"1"`
	OrderNo    string     `json:"orderNo" dc:"已完成订单业务单号，供展示与核对" eg:"O20261130001"`
	CustomerID int64      `json:"customerId" dc:"原评价客户" eg:"1"`
	Score      int        `json:"score" dc:"客户原始评分，1至5" eg:"5"`
	Content    string     `json:"content" dc:"客户原文，平台不可修改" eg:"打印效果很好"`
	Visibility Visibility `json:"visibility" dc:"visible展示、hidden隐藏" eg:"visible"`
	Reply      string     `json:"reply" dc:"平台回复" eg:"感谢支持"`
	RepliedBy  string     `json:"repliedBy" dc:"回复人的宿主用户域标识" eg:"1"`
	RepliedAt  int64      `json:"repliedAt" dc:"回复时刻，Unix timestamp in milliseconds，未回复为0" eg:"1796039375000"`
	CreatedAt  int64      `json:"createdAt" dc:"评价时刻，Unix timestamp in milliseconds" eg:"1796039375000"`
}

// ClaimLine accepts only the printed line ID and damaged quantity, never an amount.
type ClaimLine struct {
	OrderItemID int64 `json:"orderItemId" dc:"原订单打印明细主键" eg:"1"`
	Quantity    int   `json:"quantity" dc:"该明细本次申请的受损件数，不超过可申请数量" eg:"1"`
}

// Decision is the explicit platform action on a typed after-sale request.
type Decision struct {
	EditToken  string                `json:"editToken" v:"required|length:64,64" dc:"本次打开工单的编辑令牌" eg:"20ce0e1189af45f85f64bdd2f0864caab0697cc4456160d1961ac52cb7d30dd8"`
	State      domain.AfterSaleState `json:"state" v:"required" dc:"approved批准、rejected驳回、ready补印完成待补寄" eg:"approved"`
	Resolution string                `json:"resolution" v:"length:0,1000" dc:"给客户的审核说明，驳回必填，其他操作可省略" eg:"已核实破损情况"`
}
