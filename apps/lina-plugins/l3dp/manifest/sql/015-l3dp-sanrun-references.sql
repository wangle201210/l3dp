-- Match the plugin's 128-byte validation limit for Sanrun payment and refund IDs.
-- Widen the original IDs in place, retaining existing values, constraints and indexes.
ALTER TABLE plugin_l3dp_payment ALTER COLUMN provider_trade_no TYPE VARCHAR(128);
ALTER TABLE plugin_l3dp_refund ALTER COLUMN provider_refund_no TYPE VARCHAR(128);
