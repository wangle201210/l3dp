-- Keep file-specific failures independent of recoverable platform outages.
-- Structural DDL only; old attempt counts remain available for operational backoff.
ALTER TABLE plugin_l3dp_model
    ADD COLUMN IF NOT EXISTS source_failure_count INTEGER NOT NULL DEFAULT 0 CHECK (source_failure_count >= 0);
COMMENT ON COLUMN plugin_l3dp_model.source_failure_count IS '文件执行失败次数；解析自身超时、进程信号终止或非法输出计数，平台故障不计';
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_item_model ON plugin_l3dp_order_item (model_id);
