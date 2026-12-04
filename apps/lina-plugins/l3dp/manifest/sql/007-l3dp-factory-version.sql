-- Preserve concurrent factory edits with the same version contract as other master data.
-- Structural DDL only; existing rows start at version zero and repeated execution is safe.
ALTER TABLE plugin_l3dp_factory
    ADD COLUMN IF NOT EXISTS version INTEGER NOT NULL DEFAULT 0 CHECK (version >= 0);
COMMENT ON COLUMN plugin_l3dp_factory.version IS '乐观锁版本，更新时必须匹配读取版本';
