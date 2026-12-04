-- Bound accepted-order dashboard aggregation by commercial payment time, independently of receipt rows.
-- This is structural DDL only; it preserves all business data and is safe to execute repeatedly.
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_paid
    ON plugin_l3dp_order (paid_at, shop_id)
    WHERE paid_at IS NOT NULL;
