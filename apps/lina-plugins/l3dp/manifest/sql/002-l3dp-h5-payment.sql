-- H5 migration DDL only. Reentrant for both plugin installation and upgrade.
-- Existing business rows retain their original JSAPI scenario; no external operation is triggered.
ALTER TABLE plugin_l3dp_payment
    ADD COLUMN IF NOT EXISTS channel VARCHAR(16) NOT NULL DEFAULT 'jsapi';
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'plugin_l3dp_payment'::regclass
          AND conname = 'plugin_l3dp_payment_channel_check'
    ) THEN
        ALTER TABLE plugin_l3dp_payment ADD CONSTRAINT plugin_l3dp_payment_channel_check
            CHECK (channel IN ('jsapi', 'h5'));
    END IF;
END $$;
COMMENT ON COLUMN plugin_l3dp_payment.channel IS '服务端支付场景快照：公众号JSAPI或微信外H5；活动原单不允许混用';
