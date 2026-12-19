-- Expiry is a distinct, unpaid terminal state. Only the payment worker may close
-- real orders after reconciling their original attempts, never the migration.
ALTER TABLE plugin_l3dp_order DROP CONSTRAINT IF EXISTS plugin_l3dp_order_status_check;
ALTER TABLE plugin_l3dp_order ADD CONSTRAINT plugin_l3dp_order_status_check CHECK (
    status IN ('pending_painting','pending_payment','pending_review','pending_production','producing',
               'pending_shipment','shipped','completed','cancelled','refunding','refunded','expired')
    AND (status <> 'expired' OR (paid_at IS NULL AND payment_expires_at IS NOT NULL AND cancelled_at IS NULL))
);

INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES
    (0, 'l3dp_order_status', '已失效', 'expired', 11, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (0, 'l3dp_order_event', '超时未支付，订单失效', 'payment_expired', 14, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
    ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
