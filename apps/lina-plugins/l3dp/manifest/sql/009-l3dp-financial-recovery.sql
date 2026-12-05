-- Keep the weekly candidate set limited to orders that have not been reserved.
ALTER TABLE plugin_l3dp_order ADD COLUMN IF NOT EXISTS settlement_id BIGINT;
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_plugin_l3dp_order_settlement') THEN
        ALTER TABLE plugin_l3dp_order ADD CONSTRAINT fk_plugin_l3dp_order_settlement
            FOREIGN KEY (settlement_id, shop_id) REFERENCES plugin_l3dp_settlement(id, shop_id) ON DELETE RESTRICT;
    END IF;
END $$;
UPDATE plugin_l3dp_order AS o SET settlement_id = i.settlement_id
    FROM plugin_l3dp_settlement_item AS i WHERE i.order_id = o.id AND o.settlement_id IS NULL;
COMMENT ON COLUMN plugin_l3dp_order.settlement_id IS '已预留商户周结单；与结算明细同事务写入，金额仍以明细快照为准';
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_unsettled_cutoff ON plugin_l3dp_order (completed_at, shop_id, id)
    WHERE status = 'completed' AND settlement_id IS NULL AND shop_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_unsettled_shop ON plugin_l3dp_order (shop_id, completed_at, id)
    WHERE status = 'completed' AND settlement_id IS NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_settlement_period ON plugin_l3dp_settlement (period_start, period_end, shop_id);

-- One business full refund may be reconciled with one verified provider-side resolution; its original request number is immutable.
ALTER TABLE plugin_l3dp_refund ADD COLUMN IF NOT EXISTS resolution_refund_no VARCHAR(64);
CREATE UNIQUE INDEX IF NOT EXISTS idx_plugin_l3dp_refund_resolution ON plugin_l3dp_refund(resolution_refund_no)
    WHERE resolution_refund_no IS NOT NULL;
COMMENT ON COLUMN plugin_l3dp_refund.resolution_refund_no IS '平台人工核对成功的支付平台退款商户单号；不替换原失败请求号，不允许跨退款复用';
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES
    (0, 'l3dp_order_event', '退款失败待处理', 'refund_failed', 30, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (0, 'l3dp_order_event', '人工核实退款完成', 'refund_reconciled', 31, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (0, 'l3dp_order_event', '退款结果待核对', 'refund_attention', 32, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
    ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
