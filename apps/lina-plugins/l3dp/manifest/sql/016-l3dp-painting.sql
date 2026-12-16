-- Keep the original print quote immutable and record the later whole-order fee separately.
ALTER TABLE plugin_l3dp_order
    ADD COLUMN IF NOT EXISTS painting BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS painting_file_ids JSONB NOT NULL DEFAULT '[]',
    ADD COLUMN IF NOT EXISTS painting_amount_fen BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS painting_quoted_at TIMESTAMPTZ;
COMMENT ON COLUMN plugin_l3dp_order.painting IS '整单需要上色';
COMMENT ON COLUMN plugin_l3dp_order.painting_file_ids IS '本人上传的私有效果图标识数组，最多三张';
COMMENT ON COLUMN plugin_l3dp_order.painting_amount_fen IS '整单上色费（分），不参与分佣';
COMMENT ON COLUMN plugin_l3dp_order.painting_quoted_at IS '平台确认上色费时刻，作为上色订单付款期限起点';

ALTER TABLE plugin_l3dp_order
    DROP CONSTRAINT IF EXISTS plugin_l3dp_order_status_check,
    DROP CONSTRAINT IF EXISTS plugin_l3dp_order_check1,
    DROP CONSTRAINT IF EXISTS plugin_l3dp_order_painting_check;
ALTER TABLE plugin_l3dp_order ADD CONSTRAINT plugin_l3dp_order_status_check CHECK (
    status IN ('pending_painting','pending_payment','pending_review','pending_production','producing',
               'pending_shipment','shipped','completed','cancelled','refunding','refunded','expired')
    AND (status <> 'expired' OR (paid_at IS NULL AND payment_expires_at IS NOT NULL AND cancelled_at IS NULL))
);
ALTER TABLE plugin_l3dp_order ADD CONSTRAINT plugin_l3dp_order_check1 CHECK (
    total_amount_fen = goods_amount_fen - discount_amount_fen + shipping_amount_fen + rush_amount_fen + painting_amount_fen
);
ALTER TABLE plugin_l3dp_order ADD CONSTRAINT plugin_l3dp_order_painting_check CHECK (
    jsonb_array_length(painting_file_ids) <= 3 AND
    ((NOT painting AND painting_file_ids = '[]' AND painting_amount_fen = 0 AND painting_quoted_at IS NULL AND status <> 'pending_painting')
    OR (painting AND painting_quoted_at IS NULL AND painting_amount_fen = 0 AND payment_expires_at IS NULL
        AND paid_at IS NULL AND status IN ('pending_painting','cancelled'))
    OR (painting AND painting_quoted_at IS NOT NULL AND painting_amount_fen BETWEEN 1 AND 1000000000
        AND payment_expires_at IS NOT NULL AND status <> 'pending_painting'))
);

INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES
    (0, 'l3dp_order_status', '待上色报价', 'pending_painting', 0, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (0, 'l3dp_order_event', '已确认上色费', 'painting_quoted', 15, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
    ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
