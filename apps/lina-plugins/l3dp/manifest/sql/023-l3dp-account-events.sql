-- Account history is append-only. It never changes the customer's permanent shop attribution.
CREATE TABLE IF NOT EXISTS plugin_l3dp_account_event (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES plugin_l3dp_customer(id) ON DELETE RESTRICT,
    actor_id VARCHAR(64) NOT NULL CHECK (btrim(actor_id) <> ''),
    action VARCHAR(16) NOT NULL CHECK (action IN ('bind', 'unbind', 'release')),
    subject_hash VARCHAR(64) NOT NULL CHECK (
        subject_hash ~ '^[0-9a-f]{64}$' OR (action = 'release' AND subject_hash = '')
    ),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
COMMENT ON TABLE plugin_l3dp_account_event IS '客户微信绑定、解绑与手机号释放记录，永久保留';
COMMENT ON COLUMN plugin_l3dp_account_event.id IS '事件自增主键，最新事件编号作为客户账号变更版本';
COMMENT ON COLUMN plugin_l3dp_account_event.customer_id IS '客户业务档案主键';
COMMENT ON COLUMN plugin_l3dp_account_event.actor_id IS '实际操作人的宿主账号标识';
COMMENT ON COLUMN plugin_l3dp_account_event.action IS '绑定微信 bind、解绑微信 unbind、释放手机号 release';
COMMENT ON COLUMN plugin_l3dp_account_event.subject_hash IS '完整微信身份（含代次）的 SHA-256 摘要，未绑定微信时释放手机号为空串';
COMMENT ON COLUMN plugin_l3dp_account_event.created_at IS '事件发生时间，绑定事件记录实际绑定时间';
CREATE INDEX IF NOT EXISTS plugin_l3dp_account_event_latest_idx
    ON plugin_l3dp_account_event(customer_id, id DESC);
COMMENT ON TABLE plugin_l3dp_wechat_binding IS '微信登录绑定代次，原账号删除后重新授权或平台解除绑定时递增，永久保留防止复用旧代次';
