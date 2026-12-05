-- Keep the official source filename as business archive metadata without per-row file-center reads.
ALTER TABLE plugin_l3dp_model ADD COLUMN IF NOT EXISTS source_filename TEXT NOT NULL DEFAULT '';
COMMENT ON COLUMN plugin_l3dp_model.source_filename IS '官方文件中心原始文件名的basename快照；旧记录可为空，展示回退模型编号';
COMMENT ON COLUMN plugin_l3dp_model.size_bytes IS '服务端读取原件时确认的字节数快照；新上传单文件不超过100MiB，每单不同原件合计不超过500MiB';
