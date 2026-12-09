-- Customer activity and account-specific read cursors are order UI metadata.
-- DDL only. Historical orders remain at zero; no notifications or business history are backfilled.
ALTER TABLE plugin_l3dp_order
    ADD COLUMN IF NOT EXISTS customer_activity_version BIGINT NOT NULL DEFAULT 0 CHECK (customer_activity_version >= 0);
COMMENT ON COLUMN plugin_l3dp_order.customer_activity_version IS '客户真实动作版本；独立于商业乐观锁，历史默认为0，不回填';

CREATE TABLE IF NOT EXISTS plugin_l3dp_order_read (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL,
    order_id BIGINT NOT NULL REFERENCES plugin_l3dp_order(id),
    seen_version BIGINT NOT NULL DEFAULT 0 CHECK (seen_version >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
COMMENT ON TABLE plugin_l3dp_order_read IS '订单已阅游标；每个后台账号独立，只保留不删除，不属于消息或投递系统';
COMMENT ON COLUMN plugin_l3dp_order_read.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_order_read.user_id IS '官方用户域标识；无宿主内部表关联';
COMMENT ON COLUMN plugin_l3dp_order_read.order_id IS '本账号曾查看的订单主键；读取前仍校验当前订单权限';
COMMENT ON COLUMN plugin_l3dp_order_read.seen_version IS '本人实际已展示的客户动作版本，只允许单调推进';
COMMENT ON COLUMN plugin_l3dp_order_read.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_order_read.updated_at IS '更新时间，由GoFrame维护';
CREATE UNIQUE INDEX IF NOT EXISTS plugin_l3dp_order_read_user_order_uk
    ON plugin_l3dp_order_read(user_id, order_id) INCLUDE (seen_version);
CREATE INDEX IF NOT EXISTS plugin_l3dp_order_activity_id_idx
    ON plugin_l3dp_order(id DESC) INCLUDE (customer_activity_version, status, shop_id)
    WHERE customer_activity_version > 0;
CREATE INDEX IF NOT EXISTS plugin_l3dp_order_shop_activity_id_idx
    ON plugin_l3dp_order(shop_id, id DESC) INCLUDE (customer_activity_version, status)
    WHERE customer_activity_version > 0;
