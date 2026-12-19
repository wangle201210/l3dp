-- Only new customer messages generate attention. Do not mark historical tickets unread.
ALTER TABLE plugin_l3dp_service_ticket
    ADD COLUMN IF NOT EXISTS last_customer_message_id BIGINT NOT NULL DEFAULT 0 CHECK (last_customer_message_id >= 0);
COMMENT ON COLUMN plugin_l3dp_service_ticket.last_customer_message_id IS '最新客户消息编号，启用前的历史消息不提示';
CREATE INDEX IF NOT EXISTS plugin_l3dp_ticket_customer_message_idx
    ON plugin_l3dp_service_ticket(last_customer_message_id DESC) INCLUDE (id)
    WHERE last_customer_message_id > 0;

CREATE TABLE IF NOT EXISTS plugin_l3dp_ticket_read (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL,
    ticket_id BIGINT NOT NULL REFERENCES plugin_l3dp_service_ticket(id) ON DELETE CASCADE,
    seen_message_id BIGINT NOT NULL CHECK (seen_message_id > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
COMMENT ON TABLE plugin_l3dp_ticket_read IS '每位平台客服独立的工单已读位置';
COMMENT ON COLUMN plugin_l3dp_ticket_read.id IS '自增主键';
COMMENT ON COLUMN plugin_l3dp_ticket_read.user_id IS '宿主账号标识';
COMMENT ON COLUMN plugin_l3dp_ticket_read.ticket_id IS '客服工单';
COMMENT ON COLUMN plugin_l3dp_ticket_read.seen_message_id IS '当前账号已看到的最新客户消息编号';
COMMENT ON COLUMN plugin_l3dp_ticket_read.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_ticket_read.updated_at IS '更新时间，由GoFrame维护';
CREATE UNIQUE INDEX IF NOT EXISTS plugin_l3dp_ticket_read_user_ticket_uk
    ON plugin_l3dp_ticket_read(user_id, ticket_id) INCLUDE (seen_message_id);
