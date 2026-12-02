-- Sanrun payment DDL only: preserve existing records while accepting the two confirmed new methods.
-- The first migration may still contain prior demo snapshots; public APIs accept only the new methods.
ALTER TABLE plugin_l3dp_payment ADD COLUMN IF NOT EXISTS is_sandbox BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE plugin_l3dp_payment DROP CONSTRAINT IF EXISTS plugin_l3dp_payment_channel_check;
ALTER TABLE plugin_l3dp_payment ADD CONSTRAINT plugin_l3dp_payment_channel_check
    CHECK (channel IN ('jsapi', 'h5', 'wx_native', 'ali_wap'));
ALTER TABLE plugin_l3dp_payment ALTER COLUMN channel SET DEFAULT 'wx_native';

-- Only an outstanding attempt must be unique. Every verified receipt must remain recordable,
-- including a late payment on a previously closed attempt after another receipt was accepted.
-- Commercial order locking, rather than this partial index, decides the one accepted order payment.
DROP INDEX IF EXISTS uk_plugin_l3dp_payment_live_order;
CREATE UNIQUE INDEX uk_plugin_l3dp_payment_live_order ON plugin_l3dp_payment (order_id)
    WHERE status IN ('created', 'waiting', 'unknown');

COMMENT ON COLUMN plugin_l3dp_payment.channel IS '支付方式快照；新请求仅wx_native微信扫码或ali_wap支付宝网页，旧记录只读保留';
COMMENT ON COLUMN plugin_l3dp_payment.is_sandbox IS '独立三润测试应用的支付标记；查询保留，不代表真实资金入账';
COMMENT ON COLUMN plugin_l3dp_payment.prepay_reference IS '三润支付订单标识，不保存二维码、临时跳转地址或密钥';
COMMENT ON COLUMN plugin_l3dp_payment.provider_trade_no IS '经应用及商户验证的三润payOrderId，用于原支付与退款关联';
COMMENT ON COLUMN plugin_l3dp_payment.paid_at IS '本系统首次核实收款成功的时刻；三润当前契约未提供渠道实际成功时刻';
COMMENT ON COLUMN plugin_l3dp_refund.provider_refund_no IS '经应用及商户验证的三润退款订单标识';
COMMENT ON COLUMN plugin_l3dp_refund.refunded_at IS '本系统首次核实原单全额退款成功的时刻';
