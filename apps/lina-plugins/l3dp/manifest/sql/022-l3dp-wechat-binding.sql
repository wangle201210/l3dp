-- A monotonic cursor only for WeChat identities whose linked account was deleted.
CREATE TABLE IF NOT EXISTS plugin_l3dp_wechat_binding (
    identity_hash VARCHAR(64) PRIMARY KEY,
    generation BIGINT NOT NULL CHECK (generation > 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
COMMENT ON TABLE plugin_l3dp_wechat_binding IS '微信登录绑定代次，仅原账号删除后创建，永久保留防止复用旧代次';
COMMENT ON COLUMN plugin_l3dp_wechat_binding.identity_hash IS '公众号与已核验微信身份的摘要，不保存明文标识';
COMMENT ON COLUMN plugin_l3dp_wechat_binding.generation IS '当前绑定代次，初始无记录为零，只递增';
COMMENT ON COLUMN plugin_l3dp_wechat_binding.updated_at IS '最近一次推进代次的时间';
