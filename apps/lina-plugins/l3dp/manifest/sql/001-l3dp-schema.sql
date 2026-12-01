-- 001: l3dp lean initial schema
-- 依据需求.md：单平台，资料软删除，交易保留；收货地址簿保留。
-- 已清理独立绑定、报价主从、生产任务和工厂能力矩阵；不预置未确认的业务功能。
-- 账号、认证、文件、公告、通知、调度、锁、字典、配置和通用日志复用官方能力。
-- 仅DDL与必要字典Seed，无账号、材料价格、演示订单或现有数据库清理语句。

CREATE TABLE IF NOT EXISTS plugin_l3dp_shop (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(32) NOT NULL UNIQUE,
    name VARCHAR(128) NOT NULL,
    contact_name VARCHAR(64) NOT NULL DEFAULT '',
    contact_phone VARCHAR(32) NOT NULL DEFAULT '',
    address VARCHAR(512) NOT NULL DEFAULT '',
    qrcode_file_id VARCHAR(64),
    commission_rate_bps INTEGER NOT NULL DEFAULT 1000 CHECK (commission_rate_bps BETWEEN 0 AND 10000),
    payee_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(24) NOT NULL DEFAULT 'active',
    version INTEGER NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    updated_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ,
    CHECK (status IN ('active','disabled'))
);
COMMENT ON TABLE plugin_l3dp_shop IS '传统图文打印店';
COMMENT ON COLUMN plugin_l3dp_shop.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_shop.code IS '永久商户业务编码；软删除后也不复用';
COMMENT ON COLUMN plugin_l3dp_shop.name IS '商户名称';
COMMENT ON COLUMN plugin_l3dp_shop.contact_name IS '联系人';
COMMENT ON COLUMN plugin_l3dp_shop.contact_phone IS '联系电话';
COMMENT ON COLUMN plugin_l3dp_shop.address IS '门店地址';
COMMENT ON COLUMN plugin_l3dp_shop.qrcode_file_id IS '官方filecap.FileID；二维码生成内容属于本业务，上传和存储复用文件中心';
COMMENT ON COLUMN plugin_l3dp_shop.commission_rate_bps IS '分佣万分比，1000等于10%；仅影响后续订单';
COMMENT ON COLUMN plugin_l3dp_shop.payee_snapshot IS '商户结算收款信息，敏感信息应加密或掩码';
COMMENT ON COLUMN plugin_l3dp_shop.status IS 'active、disabled；停用不解除客户永久绑定';
COMMENT ON COLUMN plugin_l3dp_shop.version IS '资料与分佣配置乐观锁版本';
COMMENT ON COLUMN plugin_l3dp_shop.created_by IS '宿主用户域标识；通过usercap解析，不关联宿主内部表';
COMMENT ON COLUMN plugin_l3dp_shop.updated_by IS '最后操作的宿主用户域标识';
COMMENT ON COLUMN plugin_l3dp_shop.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_shop.updated_at IS '更新时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_shop.deleted_at IS '资料软删除时间；不清除历史引用或释放永久绑定';

CREATE TABLE IF NOT EXISTS plugin_l3dp_customer (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    host_user_id VARCHAR(64) NOT NULL UNIQUE,
    shop_id BIGINT REFERENCES plugin_l3dp_shop(id) ON DELETE RESTRICT,
    bound_at TIMESTAMPTZ,
    registered_at TIMESTAMPTZ,
    remark VARCHAR(512) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (id, shop_id),
    CHECK ((shop_id IS NULL AND bound_at IS NULL) OR (shop_id IS NOT NULL AND bound_at IS NOT NULL))
);
ALTER TABLE plugin_l3dp_customer ADD COLUMN IF NOT EXISTS registered_at TIMESTAMPTZ;
COMMENT ON TABLE plugin_l3dp_customer IS '客户业务档案与首次扫码商户；账号身份复用宿主';
COMMENT ON COLUMN plugin_l3dp_customer.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_customer.host_user_id IS '宿主usercap.UserID；不保存账号密码或另发会话';
COMMENT ON COLUMN plugin_l3dp_customer.shop_id IS '首次有效扫码商户；只允许从未绑定赋值一次';
COMMENT ON COLUMN plugin_l3dp_customer.bound_at IS '首次绑定时间；商户停用和软删除不清空';
COMMENT ON COLUMN plugin_l3dp_customer.registered_at IS '微信登录后显式确认注册时间；为空时不得上传模型或下单';
COMMENT ON COLUMN plugin_l3dp_customer.remark IS '平台业务备注，不重复维护昵称、头像、手机号或账号状态';
COMMENT ON COLUMN plugin_l3dp_customer.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_customer.updated_at IS '更新时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_shop_user (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    shop_id BIGINT NOT NULL REFERENCES plugin_l3dp_shop(id) ON DELETE RESTRICT,
    host_user_id VARCHAR(64) NOT NULL UNIQUE,
    status VARCHAR(24) NOT NULL DEFAULT 'active',
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    updated_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (status IN ('active','disabled'))
);
COMMENT ON TABLE plugin_l3dp_shop_user IS '宿主管理账号与商户的数据范围映射';
COMMENT ON COLUMN plugin_l3dp_shop_user.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_shop_user.shop_id IS '所属商户';
COMMENT ON COLUMN plugin_l3dp_shop_user.host_user_id IS 'usercap.UserID原值，不保存密码或复制sys_user';
COMMENT ON COLUMN plugin_l3dp_shop_user.status IS 'active、disabled；撤销映射用停用';
COMMENT ON COLUMN plugin_l3dp_shop_user.created_by IS '宿主用户域标识；通过usercap解析，不关联宿主内部表';
COMMENT ON COLUMN plugin_l3dp_shop_user.updated_by IS '最后操作的宿主用户域标识';
COMMENT ON COLUMN plugin_l3dp_shop_user.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_shop_user.updated_at IS '更新时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_factory (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(32) NOT NULL UNIQUE,
    name VARCHAR(128) NOT NULL,
    contact_name VARCHAR(64) NOT NULL,
    contact_phone VARCHAR(32) NOT NULL,
    province VARCHAR(64) NOT NULL DEFAULT '',
    city VARCHAR(64) NOT NULL DEFAULT '',
    district VARCHAR(64) NOT NULL DEFAULT '',
    address VARCHAR(512) NOT NULL,
    supported_process_codes JSONB NOT NULL DEFAULT '[]'::jsonb,
    max_concurrent_orders INTEGER NOT NULL DEFAULT 0 CHECK (max_concurrent_orders BETWEEN 0 AND 10000),
    status VARCHAR(24) NOT NULL DEFAULT 'active',
    remark VARCHAR(1000) NOT NULL DEFAULT '',
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    updated_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ,
    CHECK (status IN ('active','disabled'))
);
ALTER TABLE plugin_l3dp_factory ADD COLUMN IF NOT EXISTS supported_process_codes JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE plugin_l3dp_factory ADD COLUMN IF NOT EXISTS max_concurrent_orders INTEGER NOT NULL DEFAULT 0 CHECK (max_concurrent_orders BETWEEN 0 AND 10000);
COMMENT ON TABLE plugin_l3dp_factory IS '3D打印工厂；首期由平台协调，不要求工厂独立登录';
COMMENT ON COLUMN plugin_l3dp_factory.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_factory.code IS '工厂业务编码，不复用';
COMMENT ON COLUMN plugin_l3dp_factory.name IS '工厂名称';
COMMENT ON COLUMN plugin_l3dp_factory.contact_name IS '取件联系人';
COMMENT ON COLUMN plugin_l3dp_factory.contact_phone IS '取件联系电话';
COMMENT ON COLUMN plugin_l3dp_factory.province IS '寄件省';
COMMENT ON COLUMN plugin_l3dp_factory.city IS '寄件市';
COMMENT ON COLUMN plugin_l3dp_factory.district IS '寄件区县';
COMMENT ON COLUMN plugin_l3dp_factory.address IS '寄件详细地址';
COMMENT ON COLUMN plugin_l3dp_factory.supported_process_codes IS '工厂明确支持的工艺字典值；空数组不参与智能推荐';
COMMENT ON COLUMN plugin_l3dp_factory.max_concurrent_orders IS '待生产与生产中订单合计上限，0表示未设置，不冒充设备产能';
COMMENT ON COLUMN plugin_l3dp_factory.status IS 'active、disabled';
COMMENT ON COLUMN plugin_l3dp_factory.remark IS '内部生产协调说明';
COMMENT ON COLUMN plugin_l3dp_factory.created_by IS '宿主用户域标识；通过usercap解析，不关联宿主内部表';
COMMENT ON COLUMN plugin_l3dp_factory.updated_by IS '最后操作的宿主用户域标识';
COMMENT ON COLUMN plugin_l3dp_factory.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_factory.updated_at IS '更新时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_factory.deleted_at IS '资料软删除时间；不清除历史引用或释放永久绑定';

CREATE TABLE IF NOT EXISTS plugin_l3dp_material (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(32) NOT NULL UNIQUE,
    name VARCHAR(128) NOT NULL,
    process_code VARCHAR(32) NOT NULL DEFAULT '',
    color VARCHAR(64) NOT NULL DEFAULT '',
    image_file_id VARCHAR(64),
    description TEXT NOT NULL DEFAULT '',
    density_g_cm3 NUMERIC(14,6) NOT NULL CHECK (density_g_cm3 > 0),
    price_per_gram_fen NUMERIC(16,6) NOT NULL CHECK (price_per_gram_fen > 0),
    pricing_params JSONB NOT NULL DEFAULT '{}'::jsonb,
    sort INTEGER NOT NULL DEFAULT 0,
    status VARCHAR(24) NOT NULL DEFAULT 'active',
    version INTEGER NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    updated_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ,
    CHECK (status IN ('active','disabled'))
);
COMMENT ON TABLE plugin_l3dp_material IS '材料与自动报价所需参数；不固化PRD参考克价';
COMMENT ON COLUMN plugin_l3dp_material.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_material.code IS '材料业务编码，不复用';
COMMENT ON COLUMN plugin_l3dp_material.name IS '材料名称';
COMMENT ON COLUMN plugin_l3dp_material.process_code IS '打印工艺字典值，开通哪些工艺由业务配置';
COMMENT ON COLUMN plugin_l3dp_material.color IS '材料颜色';
COMMENT ON COLUMN plugin_l3dp_material.image_file_id IS '官方filecap.FileID；不复制图片元数据或对象存储位置';
COMMENT ON COLUMN plugin_l3dp_material.description IS '材料说明';
COMMENT ON COLUMN plugin_l3dp_material.density_g_cm3 IS '密度，克每立方厘米，按材料填写';
COMMENT ON COLUMN plugin_l3dp_material.price_per_gram_fen IS '每克价格，单位分；允许小数分';
COMMENT ON COLUMN plugin_l3dp_material.pricing_params IS '估重策略及参数；最终有效参数需写入报价快照';
COMMENT ON COLUMN plugin_l3dp_material.sort IS '排序';
COMMENT ON COLUMN plugin_l3dp_material.status IS 'active、disabled';
COMMENT ON COLUMN plugin_l3dp_material.version IS '报价配置版本';
COMMENT ON COLUMN plugin_l3dp_material.created_by IS '宿主用户域标识；通过usercap解析，不关联宿主内部表';
COMMENT ON COLUMN plugin_l3dp_material.updated_by IS '最后操作的宿主用户域标识';
COMMENT ON COLUMN plugin_l3dp_material.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_material.updated_at IS '更新时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_material.deleted_at IS '资料软删除时间；不清除历史引用或释放永久绑定';

CREATE TABLE IF NOT EXISTS plugin_l3dp_address (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES plugin_l3dp_customer(id) ON DELETE RESTRICT,
    receiver_name VARCHAR(64) NOT NULL,
    receiver_phone VARCHAR(32) NOT NULL,
    province VARCHAR(64) NOT NULL,
    city VARCHAR(64) NOT NULL,
    district VARCHAR(64) NOT NULL DEFAULT '',
    address VARCHAR(512) NOT NULL,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);
COMMENT ON TABLE plugin_l3dp_address IS '客户地址簿；订单保留独立地址快照';
COMMENT ON COLUMN plugin_l3dp_address.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_address.customer_id IS '所属客户';
COMMENT ON COLUMN plugin_l3dp_address.receiver_name IS '收件人';
COMMENT ON COLUMN plugin_l3dp_address.receiver_phone IS '收件电话';
COMMENT ON COLUMN plugin_l3dp_address.province IS '省';
COMMENT ON COLUMN plugin_l3dp_address.city IS '市';
COMMENT ON COLUMN plugin_l3dp_address.district IS '区县';
COMMENT ON COLUMN plugin_l3dp_address.address IS '详细地址';
COMMENT ON COLUMN plugin_l3dp_address.is_default IS '是否默认，活动地址最多一个默认项';
COMMENT ON COLUMN plugin_l3dp_address.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_address.updated_at IS '更新时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_address.deleted_at IS '资料软删除时间；不清除历史引用或释放永久绑定';

CREATE TABLE IF NOT EXISTS plugin_l3dp_model (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES plugin_l3dp_customer(id) ON DELETE RESTRICT,
    source_file_id VARCHAR(64) NOT NULL UNIQUE,
    size_bytes BIGINT NOT NULL CHECK (size_bytes BETWEEN 1 AND 524288000),
    sha256 CHAR(64) NOT NULL,
    extension VARCHAR(8) NOT NULL,
    archive_storage_path VARCHAR(512) UNIQUE,
    archived_at TIMESTAMPTZ,
    parse_status VARCHAR(24) NOT NULL DEFAULT 'pending',
    parse_version VARCHAR(32) NOT NULL DEFAULT '',
    base_metrics JSONB NOT NULL DEFAULT '{}'::jsonb,
    preview_file_id VARCHAR(64),
    parse_error VARCHAR(1000) NOT NULL DEFAULT '',
    parsed_at TIMESTAMPTZ,
    next_action_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    last_attempt_at TIMESTAMPTZ,
    version INTEGER NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (customer_id, sha256),
    CHECK (extension IN ('stl','stp','step','obj','3mf')),
    CHECK (parse_status IN ('pending','processing','ready','failed')),
    CHECK ((archive_storage_path IS NULL AND archived_at IS NULL) OR (archive_storage_path IS NOT NULL AND archived_at IS NOT NULL))
);
ALTER TABLE plugin_l3dp_model ADD COLUMN IF NOT EXISTS size_bytes BIGINT NOT NULL CHECK (size_bytes BETWEEN 1 AND 524288000);
COMMENT ON TABLE plugin_l3dp_model IS '模型及不可变的基础解析结果';
COMMENT ON COLUMN plugin_l3dp_model.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_model.customer_id IS '模型所有者';
COMMENT ON COLUMN plugin_l3dp_model.source_file_id IS '官方filecap.FileID；原始模型由文件中心管理';
COMMENT ON COLUMN plugin_l3dp_model.size_bytes IS '服务端读取原件时确认的字节数快照；单次及每单不同模型合计不超过500MiB';
COMMENT ON COLUMN plugin_l3dp_model.sha256 IS '服务端确认的模型内容摘要';
COMMENT ON COLUMN plugin_l3dp_model.extension IS '只允许stl、stp、step、obj、3mf';
COMMENT ON COLUMN plugin_l3dp_model.archive_storage_path IS '模型首次进入交易时通过官方Storage保留的原件路径；同模型多订单复用';
COMMENT ON COLUMN plugin_l3dp_model.archived_at IS '原件归档完成时间；付款前确认归档可用';
COMMENT ON COLUMN plugin_l3dp_model.parse_status IS 'pending、processing、ready、failed';
COMMENT ON COLUMN plugin_l3dp_model.parse_version IS '解析器版本；重解析不改变已下单规格快照';
COMMENT ON COLUMN plugin_l3dp_model.base_metrics IS '基础几何指标，统一毫米；保留是否假定单位的标记';
COMMENT ON COLUMN plugin_l3dp_model.preview_file_id IS '官方filecap.FileID；仅保存解析生成物的引用';
COMMENT ON COLUMN plugin_l3dp_model.parse_error IS '解析失败原因';
COMMENT ON COLUMN plugin_l3dp_model.parsed_at IS '解析完成时间';
COMMENT ON COLUMN plugin_l3dp_model.next_action_at IS '宿主调度器下次允许处理本模型的时刻';
COMMENT ON COLUMN plugin_l3dp_model.attempt_count IS '本模型解析尝试次数，不承担通用任务日志';
COMMENT ON COLUMN plugin_l3dp_model.last_attempt_at IS '最近一次解析开始时刻';
COMMENT ON COLUMN plugin_l3dp_model.version IS '解析结果条件提交版本，防止过期处理者覆盖新结果';
COMMENT ON COLUMN plugin_l3dp_model.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_model.updated_at IS '更新时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_order (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_no VARCHAR(40) NOT NULL UNIQUE,
    customer_id BIGINT NOT NULL REFERENCES plugin_l3dp_customer(id) ON DELETE RESTRICT,
    shop_id BIGINT REFERENCES plugin_l3dp_shop(id) ON DELETE RESTRICT,
    factory_id BIGINT REFERENCES plugin_l3dp_factory(id) ON DELETE RESTRICT,
    assigned_at TIMESTAMPTZ,
    production_started_at TIMESTAMPTZ,
    production_finished_at TIMESTAMPTZ,
    status VARCHAR(32) NOT NULL DEFAULT 'pending_payment',
    review_status VARCHAR(16) NOT NULL DEFAULT 'pending',
    reviewed_by VARCHAR(64),
    reviewed_at TIMESTAMPTZ,
    review_note VARCHAR(1000) NOT NULL DEFAULT '',
    receiver_snapshot JSONB NOT NULL,
    goods_amount_fen BIGINT NOT NULL CHECK (goods_amount_fen >= 0),
    discount_amount_fen BIGINT NOT NULL DEFAULT 0 CHECK (discount_amount_fen >= 0),
    shipping_amount_fen BIGINT NOT NULL DEFAULT 0 CHECK (shipping_amount_fen >= 0),
    rush_amount_fen BIGINT NOT NULL DEFAULT 0 CHECK (rush_amount_fen >= 0),
    pricing_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    total_amount_fen BIGINT NOT NULL CHECK (total_amount_fen > 0),
    paid_amount_fen BIGINT NOT NULL DEFAULT 0 CHECK (paid_amount_fen >= 0),
    paid_goods_amount_fen BIGINT NOT NULL DEFAULT 0 CHECK (paid_goods_amount_fen >= 0),
    commission_rate_bps INTEGER NOT NULL DEFAULT 0 CHECK (commission_rate_bps BETWEEN 0 AND 10000),
    commission_amount_fen BIGINT NOT NULL DEFAULT 0 CHECK (commission_amount_fen >= 0),
    idempotency_key VARCHAR(64) NOT NULL,
    request_hash CHAR(64) NOT NULL,
    version INTEGER NOT NULL DEFAULT 0 CHECK (version >= 0),
    paid_at TIMESTAMPTZ,
    payment_expires_at TIMESTAMPTZ,
    delivered_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    refunded_at TIMESTAMPTZ,
    remark VARCHAR(1000) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (customer_id, idempotency_key),
    UNIQUE (id, customer_id),
    UNIQUE (id, shop_id),
    UNIQUE (id, total_amount_fen),
    CHECK (status IN ('pending_payment','pending_review','pending_production','producing','pending_shipment','shipped','completed','cancelled','refunding','refunded')),
    CHECK (review_status IN ('pending','approved','rejected')),
    CHECK (discount_amount_fen <= goods_amount_fen),
    CHECK (total_amount_fen = goods_amount_fen - discount_amount_fen + shipping_amount_fen + rush_amount_fen),
    CHECK ((paid_at IS NULL AND paid_amount_fen = 0 AND paid_goods_amount_fen = 0) OR (paid_at IS NOT NULL AND paid_amount_fen = total_amount_fen AND paid_goods_amount_fen = goods_amount_fen - discount_amount_fen)),
    CHECK (commission_amount_fen = round(paid_goods_amount_fen::numeric * commission_rate_bps / 10000)::bigint),
    CHECK ((review_status = 'pending' AND reviewed_at IS NULL AND reviewed_by IS NULL) OR (review_status IN ('approved','rejected') AND reviewed_at IS NOT NULL AND reviewed_by IS NOT NULL)),
    CHECK (status NOT IN ('pending_review','pending_production','producing','pending_shipment','shipped','completed','refunding','refunded') OR paid_at IS NOT NULL),
    CHECK (status NOT IN ('pending_production','producing','pending_shipment','shipped','completed') OR review_status = 'approved'),
    CHECK (status NOT IN ('refunding','refunded') OR review_status IN ('pending','rejected')),
    CHECK (review_status <> 'rejected' OR (status IN ('refunding','refunded') AND review_note <> '')),
    CHECK (status <> 'completed' OR completed_at IS NOT NULL),
    CHECK (status <> 'refunded' OR refunded_at IS NOT NULL),
    CHECK (status <> 'cancelled' OR (paid_at IS NULL AND cancelled_at IS NOT NULL)),
    FOREIGN KEY (customer_id, shop_id) REFERENCES plugin_l3dp_customer(id, shop_id) ON DELETE RESTRICT,
    CHECK (shop_id IS NOT NULL OR (commission_rate_bps = 0 AND commission_amount_fen = 0)),
    CHECK ((factory_id IS NULL AND assigned_at IS NULL) OR (factory_id IS NOT NULL AND assigned_at IS NOT NULL)),
    CHECK (production_started_at IS NULL OR (factory_id IS NOT NULL AND assigned_at IS NOT NULL)),
    CHECK (production_finished_at IS NULL OR production_started_at IS NOT NULL),
    CHECK (status <> 'producing' OR production_started_at IS NOT NULL),
    CHECK (status NOT IN ('pending_shipment','shipped','completed') OR production_finished_at IS NOT NULL)
);
ALTER TABLE plugin_l3dp_order ADD COLUMN IF NOT EXISTS pricing_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb;
COMMENT ON TABLE plugin_l3dp_order IS '商业订单；付款、审核和分佣快照保留';
COMMENT ON COLUMN plugin_l3dp_order.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_order.order_no IS '订单业务单号';
COMMENT ON COLUMN plugin_l3dp_order.customer_id IS '客户';
COMMENT ON COLUMN plugin_l3dp_order.shop_id IS '下单时分佣商户；资料停用或软删除后仍保留';
COMMENT ON COLUMN plugin_l3dp_order.factory_id IS '平台为整单选择的工厂；改派历史记入订单事件';
COMMENT ON COLUMN plugin_l3dp_order.assigned_at IS '当前工厂分配时间';
COMMENT ON COLUMN plugin_l3dp_order.production_started_at IS '生产开始时间';
COMMENT ON COLUMN plugin_l3dp_order.production_finished_at IS '生产完成时间';
COMMENT ON COLUMN plugin_l3dp_order.status IS '商业订单状态，枚举见字典与文档';
COMMENT ON COLUMN plugin_l3dp_order.review_status IS 'pending、approved、rejected；审图通过不恢复退款资格';
COMMENT ON COLUMN plugin_l3dp_order.reviewed_by IS '审图操作人的宿主用户域标识';
COMMENT ON COLUMN plugin_l3dp_order.reviewed_at IS '审图决定时间';
COMMENT ON COLUMN plugin_l3dp_order.review_note IS '审图意见，驳回原因必填';
COMMENT ON COLUMN plugin_l3dp_order.receiver_snapshot IS '完整收件信息快照；不依赖后续地址簿改动';
COMMENT ON COLUMN plugin_l3dp_order.goods_amount_fen IS '商品原价，包含已选商品服务';
COMMENT ON COLUMN plugin_l3dp_order.discount_amount_fen IS '商品优惠金额；不代表需要优惠券系统';
COMMENT ON COLUMN plugin_l3dp_order.shipping_amount_fen IS '客户支付运费';
COMMENT ON COLUMN plugin_l3dp_order.rush_amount_fen IS '加急费快照；未开通则为0';
COMMENT ON COLUMN plugin_l3dp_order.pricing_snapshot IS '下单时计价版本、所选加急及开机后处理运费的不可变计算依据';
COMMENT ON COLUMN plugin_l3dp_order.total_amount_fen IS '订单应付总额，单位分';
COMMENT ON COLUMN plugin_l3dp_order.paid_amount_fen IS '历史实际收款总额，退款后不清零';
COMMENT ON COLUMN plugin_l3dp_order.paid_goods_amount_fen IS '商品实付，分佣唯一基数';
COMMENT ON COLUMN plugin_l3dp_order.commission_rate_bps IS '下单时商户分佣比例快照';
COMMENT ON COLUMN plugin_l3dp_order.commission_amount_fen IS '按商品实付计算的商户佣金';
COMMENT ON COLUMN plugin_l3dp_order.idempotency_key IS '客户本次下单幂等键';
COMMENT ON COLUMN plugin_l3dp_order.request_hash IS '下单参数摘要；相同幂等键不同请求应拒绝';
COMMENT ON COLUMN plugin_l3dp_order.version IS '商业状态并发版本';
COMMENT ON COLUMN plugin_l3dp_order.paid_at IS '支付成功时间';
COMMENT ON COLUMN plugin_l3dp_order.payment_expires_at IS '付款截止时刻，不固化超时分钟数';
COMMENT ON COLUMN plugin_l3dp_order.delivered_at IS '物流实际签收时间，不直接等同订单完成';
COMMENT ON COLUMN plugin_l3dp_order.completed_at IS '达到业务完成条件的时间，商户周结筛选依据';
COMMENT ON COLUMN plugin_l3dp_order.cancelled_at IS '未付款取消时间';
COMMENT ON COLUMN plugin_l3dp_order.refunded_at IS '全额退款完成时间';
COMMENT ON COLUMN plugin_l3dp_order.remark IS '客户备注';
COMMENT ON COLUMN plugin_l3dp_order.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_order.updated_at IS '更新时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_order_item (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES plugin_l3dp_order(id) ON DELETE RESTRICT,
    model_id BIGINT NOT NULL REFERENCES plugin_l3dp_model(id) ON DELETE RESTRICT,
    material_id BIGINT NOT NULL REFERENCES plugin_l3dp_material(id) ON DELETE RESTRICT,
    process_code VARCHAR(32) NOT NULL DEFAULT '',
    material_snapshot JSONB NOT NULL,
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    print_spec JSONB NOT NULL,
    estimated_weight_g NUMERIC(16,6) NOT NULL CHECK (estimated_weight_g > 0),
    unit_amount_fen BIGINT NOT NULL CHECK (unit_amount_fen >= 0),
    goods_amount_fen BIGINT NOT NULL CHECK (goods_amount_fen >= 0),
    pricing_snapshot JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (id, order_id),
    CHECK (goods_amount_fen = unit_amount_fen * quantity)
);
ALTER TABLE plugin_l3dp_order_item ADD COLUMN IF NOT EXISTS process_code VARCHAR(32) NOT NULL DEFAULT '';
COMMENT ON TABLE plugin_l3dp_order_item IS '已成交明细；打印规格和价格不可随配置变更';
COMMENT ON COLUMN plugin_l3dp_order_item.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_order_item.order_id IS '订单';
COMMENT ON COLUMN plugin_l3dp_order_item.model_id IS '模型';
COMMENT ON COLUMN plugin_l3dp_order_item.material_id IS '材料记录';
COMMENT ON COLUMN plugin_l3dp_order_item.process_code IS '成交工艺字典值快照，用于工艺筛选与统计，不随材料资料修改';
COMMENT ON COLUMN plugin_l3dp_order_item.material_snapshot IS '材料名称、工艺、颜色、图片及参数快照';
COMMENT ON COLUMN plugin_l3dp_order_item.quantity IS '成交数量';
COMMENT ON COLUMN plugin_l3dp_order_item.print_spec IS '最终毫米尺寸、体积和原文件单位等成交打印规格；首期不提供缩放编辑';
COMMENT ON COLUMN plugin_l3dp_order_item.estimated_weight_g IS '单件估重，克';
COMMENT ON COLUMN plugin_l3dp_order_item.unit_amount_fen IS '单件商品价，分';
COMMENT ON COLUMN plugin_l3dp_order_item.goods_amount_fen IS '该明细商品总价，分';
COMMENT ON COLUMN plugin_l3dp_order_item.pricing_snapshot IS '成交价格计算快照';
COMMENT ON COLUMN plugin_l3dp_order_item.created_at IS '创建时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_order_event (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES plugin_l3dp_order(id) ON DELETE RESTRICT,
    event_key VARCHAR(96) NOT NULL,
    event_type VARCHAR(48) NOT NULL,
    from_status VARCHAR(32) NOT NULL DEFAULT '',
    to_status VARCHAR(32) NOT NULL DEFAULT '',
    actor_type VARCHAR(16) NOT NULL,
    customer_id BIGINT REFERENCES plugin_l3dp_customer(id) ON DELETE RESTRICT,
    operator_id VARCHAR(64),
    note VARCHAR(1000) NOT NULL DEFAULT '',
    detail JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (order_id, event_key),
    FOREIGN KEY (order_id, customer_id) REFERENCES plugin_l3dp_order(id, customer_id) ON DELETE RESTRICT,
    CHECK ((actor_type = 'customer' AND customer_id IS NOT NULL AND operator_id IS NULL) OR (actor_type = 'operator' AND customer_id IS NULL AND operator_id IS NOT NULL) OR (actor_type = 'system' AND customer_id IS NULL AND operator_id IS NULL))
);
COMMENT ON TABLE plugin_l3dp_order_event IS '订单业务事件，不承担通用操作日志职责';
COMMENT ON COLUMN plugin_l3dp_order_event.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_order_event.order_id IS '订单';
COMMENT ON COLUMN plugin_l3dp_order_event.event_key IS '事件业务防重键，不使用自由说明充当动作类型';
COMMENT ON COLUMN plugin_l3dp_order_event.event_type IS '事件动作字典值';
COMMENT ON COLUMN plugin_l3dp_order_event.from_status IS '事件前商业状态';
COMMENT ON COLUMN plugin_l3dp_order_event.to_status IS '事件后商业状态';
COMMENT ON COLUMN plugin_l3dp_order_event.actor_type IS 'customer、operator、system';
COMMENT ON COLUMN plugin_l3dp_order_event.customer_id IS '客户动作时的客户';
COMMENT ON COLUMN plugin_l3dp_order_event.operator_id IS '管理动作时的宿主用户域标识';
COMMENT ON COLUMN plugin_l3dp_order_event.note IS '人可读说明';
COMMENT ON COLUMN plugin_l3dp_order_event.detail IS '事件附加快照，不保存支付密钥';
COMMENT ON COLUMN plugin_l3dp_order_event.created_at IS '创建时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_payment (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES plugin_l3dp_order(id) ON DELETE RESTRICT,
    payment_no VARCHAR(40) NOT NULL UNIQUE,
    provider_trade_no VARCHAR(96),
    amount_fen BIGINT NOT NULL CHECK (amount_fen > 0),
    status VARCHAR(24) NOT NULL DEFAULT 'created',
    prepay_reference VARCHAR(256) NOT NULL DEFAULT '',
    last_error VARCHAR(1000) NOT NULL DEFAULT '',
    next_action_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    last_attempt_at TIMESTAMPTZ,
    paid_at TIMESTAMPTZ,
    closed_at TIMESTAMPTZ,
    version INTEGER NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (id, order_id, amount_fen),
    FOREIGN KEY (order_id, amount_fen) REFERENCES plugin_l3dp_order(id, total_amount_fen) ON DELETE RESTRICT,
    CHECK (status IN ('created','waiting','unknown','success','closed','failed')),
    CHECK (status <> 'success' OR (paid_at IS NOT NULL AND provider_trade_no IS NOT NULL))
);
COMMENT ON TABLE plugin_l3dp_payment IS '微信支付尝试；同订单只允许一个未关闭或成功收款单';
COMMENT ON COLUMN plugin_l3dp_payment.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_payment.order_id IS '所属商业订单';
COMMENT ON COLUMN plugin_l3dp_payment.payment_no IS '平台商户支付单号，对外部请求幂等';
COMMENT ON COLUMN plugin_l3dp_payment.provider_trade_no IS '微信交易号，确认成功后填写';
COMMENT ON COLUMN plugin_l3dp_payment.amount_fen IS '收款金额，分；组合外键保证等于订单应付总额';
COMMENT ON COLUMN plugin_l3dp_payment.status IS 'created、waiting、unknown、success、closed、failed';
COMMENT ON COLUMN plugin_l3dp_payment.prepay_reference IS '微信预支付标识，不保存客户会话密钥';
COMMENT ON COLUMN plugin_l3dp_payment.last_error IS '最后一次错误';
COMMENT ON COLUMN plugin_l3dp_payment.next_action_at IS '宿主调度器下次查询或重试的时刻';
COMMENT ON COLUMN plugin_l3dp_payment.attempt_count IS '本业务操作尝试次数；通用执行记录由宿主任务日志负责';
COMMENT ON COLUMN plugin_l3dp_payment.last_attempt_at IS '最近一次对第三方发起操作时刻';
COMMENT ON COLUMN plugin_l3dp_payment.paid_at IS '第三方确认成功时间';
COMMENT ON COLUMN plugin_l3dp_payment.closed_at IS '确认关单时间';
COMMENT ON COLUMN plugin_l3dp_payment.version IS '支付状态并发版本';
COMMENT ON COLUMN plugin_l3dp_payment.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_payment.updated_at IS '更新时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_refund (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id BIGINT NOT NULL UNIQUE REFERENCES plugin_l3dp_order(id) ON DELETE RESTRICT,
    payment_id BIGINT NOT NULL,
    refund_no VARCHAR(40) NOT NULL UNIQUE,
    provider_refund_no VARCHAR(96),
    amount_fen BIGINT NOT NULL CHECK (amount_fen > 0),
    reason_type VARCHAR(32) NOT NULL,
    reason VARCHAR(1000) NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'pending',
    refunded_at TIMESTAMPTZ,
    last_error VARCHAR(1000) NOT NULL DEFAULT '',
    next_action_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    last_attempt_at TIMESTAMPTZ,
    version INTEGER NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (payment_id, order_id, amount_fen) REFERENCES plugin_l3dp_payment(id, order_id, amount_fen) ON DELETE RESTRICT,
    CHECK (reason_type IN ('before_review_cancel','review_rejected')),
    CHECK (status IN ('pending','processing','unknown','success','failed')),
    CHECK (status <> 'success' OR refunded_at IS NOT NULL)
);
COMMENT ON TABLE plugin_l3dp_refund IS '全额退款；只允许未审取消或审图驳回';
COMMENT ON COLUMN plugin_l3dp_refund.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_refund.order_id IS '订单一笔全额退款；重试复用原记录';
COMMENT ON COLUMN plugin_l3dp_refund.payment_id IS '原成功支付记录';
COMMENT ON COLUMN plugin_l3dp_refund.refund_no IS '平台退款单号，重试不变';
COMMENT ON COLUMN plugin_l3dp_refund.provider_refund_no IS '微信退款号';
COMMENT ON COLUMN plugin_l3dp_refund.amount_fen IS '原支付全额，含已收运费和加急费';
COMMENT ON COLUMN plugin_l3dp_refund.reason_type IS 'before_review_cancel、review_rejected';
COMMENT ON COLUMN plugin_l3dp_refund.reason IS '退款原因';
COMMENT ON COLUMN plugin_l3dp_refund.status IS 'pending、processing、unknown、success、failed';
COMMENT ON COLUMN plugin_l3dp_refund.refunded_at IS '退款确认成功时间';
COMMENT ON COLUMN plugin_l3dp_refund.last_error IS '第三方错误或查询信息';
COMMENT ON COLUMN plugin_l3dp_refund.next_action_at IS '宿主调度器下次查询或重试的时刻';
COMMENT ON COLUMN plugin_l3dp_refund.attempt_count IS '本业务操作尝试次数；通用执行记录由宿主任务日志负责';
COMMENT ON COLUMN plugin_l3dp_refund.last_attempt_at IS '最近一次对第三方发起操作时刻';
COMMENT ON COLUMN plugin_l3dp_refund.version IS '退款并发版本';
COMMENT ON COLUMN plugin_l3dp_refund.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_refund.updated_at IS '更新时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_shipment (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES plugin_l3dp_order(id) ON DELETE RESTRICT,
    factory_id BIGINT NOT NULL REFERENCES plugin_l3dp_factory(id) ON DELETE RESTRICT,
    request_no VARCHAR(64) NOT NULL UNIQUE,
    attempt_no INTEGER NOT NULL DEFAULT 1 CHECK (attempt_no > 0),
    carrier_product VARCHAR(64) NOT NULL,
    carrier_order_no VARCHAR(96),
    tracking_no VARCHAR(96),
    sender_snapshot JSONB NOT NULL,
    receiver_snapshot JSONB NOT NULL,
    package_snapshot JSONB NOT NULL,
    pickup_start_at TIMESTAMPTZ,
    pickup_end_at TIMESTAMPTZ,
    status VARCHAR(24) NOT NULL DEFAULT 'created',
    handed_over_at TIMESTAMPTZ,
    picked_up_at TIMESTAMPTZ,
    delivered_at TIMESTAMPTZ,
    last_error VARCHAR(1000) NOT NULL DEFAULT '',
    next_action_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    last_attempt_at TIMESTAMPTZ,
    version INTEGER NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (order_id, attempt_no),
    CHECK (status IN ('created','unknown','ordered','picked_up','delivered','cancelled','failed')),
    CHECK (status NOT IN ('picked_up','delivered') OR picked_up_at IS NOT NULL),
    CHECK (status <> 'delivered' OR delivered_at IS NOT NULL),
    CHECK (pickup_start_at IS NULL OR pickup_end_at IS NULL OR pickup_end_at > pickup_start_at)
);
COMMENT ON TABLE plugin_l3dp_shipment IS '平台顺丰寄件与工厂上门取件记录';
COMMENT ON COLUMN plugin_l3dp_shipment.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_shipment.order_id IS '商业订单';
COMMENT ON COLUMN plugin_l3dp_shipment.factory_id IS '本次寄件取件工厂；创建时从订单读取并保存';
COMMENT ON COLUMN plugin_l3dp_shipment.request_no IS '平台顺丰请求幂等号';
COMMENT ON COLUMN plugin_l3dp_shipment.attempt_no IS '原运单明确取消后的合法重新叫件序号';
COMMENT ON COLUMN plugin_l3dp_shipment.carrier_product IS '实际接入的顺丰产品';
COMMENT ON COLUMN plugin_l3dp_shipment.carrier_order_no IS '顺丰受理订单号';
COMMENT ON COLUMN plugin_l3dp_shipment.tracking_no IS '顺丰运单号，由系统获取';
COMMENT ON COLUMN plugin_l3dp_shipment.sender_snapshot IS '工厂寄件联系人、电话、地址快照';
COMMENT ON COLUMN plugin_l3dp_shipment.receiver_snapshot IS '客户收件地址快照';
COMMENT ON COLUMN plugin_l3dp_shipment.package_snapshot IS '件数、包裹参数等请求快照';
COMMENT ON COLUMN plugin_l3dp_shipment.pickup_start_at IS '预约取件开始时间';
COMMENT ON COLUMN plugin_l3dp_shipment.pickup_end_at IS '预约取件结束时间';
COMMENT ON COLUMN plugin_l3dp_shipment.status IS 'created、unknown、ordered、picked_up、delivered、cancelled、failed';
COMMENT ON COLUMN plugin_l3dp_shipment.handed_over_at IS '平台记录的工厂交件时刻';
COMMENT ON COLUMN plugin_l3dp_shipment.picked_up_at IS '顺丰确认实际揽收时刻';
COMMENT ON COLUMN plugin_l3dp_shipment.delivered_at IS '顺丰确认签收时刻';
COMMENT ON COLUMN plugin_l3dp_shipment.last_error IS '叫件或轨迹异常说明';
COMMENT ON COLUMN plugin_l3dp_shipment.next_action_at IS '宿主调度器下次查询或重试的时刻';
COMMENT ON COLUMN plugin_l3dp_shipment.attempt_count IS '本业务操作尝试次数；通用执行记录由宿主任务日志负责';
COMMENT ON COLUMN plugin_l3dp_shipment.last_attempt_at IS '最近一次对第三方发起操作时刻';
COMMENT ON COLUMN plugin_l3dp_shipment.version IS '寄件并发版本';
COMMENT ON COLUMN plugin_l3dp_shipment.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_shipment.updated_at IS '更新时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_shipment_event (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    shipment_id BIGINT NOT NULL REFERENCES plugin_l3dp_shipment(id) ON DELETE RESTRICT,
    source VARCHAR(32) NOT NULL,
    source_event_key VARCHAR(128) NOT NULL,
    event_type VARCHAR(32) NOT NULL,
    event_at TIMESTAMPTZ NOT NULL,
    description VARCHAR(1000) NOT NULL DEFAULT '',
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (shipment_id, source, source_event_key)
);
COMMENT ON TABLE plugin_l3dp_shipment_event IS '归一化物流轨迹，按第三方事件防重';
COMMENT ON COLUMN plugin_l3dp_shipment_event.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_shipment_event.shipment_id IS '寄件记录';
COMMENT ON COLUMN plugin_l3dp_shipment_event.source IS '物流事件来源，首期sf';
COMMENT ON COLUMN plugin_l3dp_shipment_event.source_event_key IS '第三方事件ID或稳定报文指纹';
COMMENT ON COLUMN plugin_l3dp_shipment_event.event_type IS 'accepted、picked_up、in_transit、delivered、exception等字典值';
COMMENT ON COLUMN plugin_l3dp_shipment_event.event_at IS '第三方事件实际发生时间';
COMMENT ON COLUMN plugin_l3dp_shipment_event.description IS '轨迹描述';
COMMENT ON COLUMN plugin_l3dp_shipment_event.payload IS '必要原始数据，敏感字段脱敏';
COMMENT ON COLUMN plugin_l3dp_shipment_event.created_at IS '创建时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_settlement (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    settlement_no VARCHAR(40) NOT NULL UNIQUE,
    shop_id BIGINT NOT NULL REFERENCES plugin_l3dp_shop(id) ON DELETE RESTRICT,
    period_start DATE NOT NULL,
    period_end DATE NOT NULL,
    cutoff_at TIMESTAMPTZ NOT NULL,
    order_count INTEGER NOT NULL CHECK (order_count >= 0),
    goods_amount_fen BIGINT NOT NULL CHECK (goods_amount_fen >= 0),
    commission_amount_fen BIGINT NOT NULL CHECK (commission_amount_fen >= 0),
    payee_snapshot JSONB NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'generated',
    confirmed_at TIMESTAMPTZ,
    paid_at TIMESTAMPTZ,
    paid_by VARCHAR(64),
    payment_reference VARCHAR(128) NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (shop_id, period_start, period_end),
    UNIQUE (id, shop_id),
    CHECK (EXTRACT(ISODOW FROM period_start) = 1 AND period_end = period_start + 7),
    CHECK (status IN ('generated','confirmed','paid')),
    CHECK (status <> 'paid' OR (paid_at IS NOT NULL AND paid_by IS NOT NULL AND payment_reference <> ''))
);
COMMENT ON TABLE plugin_l3dp_settlement IS '商户每周结算单；生成与打款分开';
COMMENT ON COLUMN plugin_l3dp_settlement.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_settlement.settlement_no IS '结算单业务号';
COMMENT ON COLUMN plugin_l3dp_settlement.shop_id IS '收佣商户；软删除商户也可结算历史收益';
COMMENT ON COLUMN plugin_l3dp_settlement.period_start IS '上海时区周一开始日期，含';
COMMENT ON COLUMN plugin_l3dp_settlement.period_end IS '下一周一日期，不含';
COMMENT ON COLUMN plugin_l3dp_settlement.cutoff_at IS '上海时区period_end零点对应的UTC时刻；由结算生成服务计算并校验，不使用依赖时区规则的CHECK';
COMMENT ON COLUMN plugin_l3dp_settlement.order_count IS '本次纳入订单数';
COMMENT ON COLUMN plugin_l3dp_settlement.goods_amount_fen IS '纳入订单商品实付合计';
COMMENT ON COLUMN plugin_l3dp_settlement.commission_amount_fen IS '应付佣金合计';
COMMENT ON COLUMN plugin_l3dp_settlement.payee_snapshot IS '生成时商户收款信息快照';
COMMENT ON COLUMN plugin_l3dp_settlement.status IS 'generated、confirmed、paid；纠纷用客服工单关联处理';
COMMENT ON COLUMN plugin_l3dp_settlement.confirmed_at IS '商户或平台完成核对时间';
COMMENT ON COLUMN plugin_l3dp_settlement.paid_at IS '实际打款时间';
COMMENT ON COLUMN plugin_l3dp_settlement.paid_by IS '打款标记人的宿主用户域标识';
COMMENT ON COLUMN plugin_l3dp_settlement.payment_reference IS '实际打款流水或凭证引用';
COMMENT ON COLUMN plugin_l3dp_settlement.version IS '结算状态并发版本';
COMMENT ON COLUMN plugin_l3dp_settlement.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_settlement.updated_at IS '更新时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_settlement_item (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    settlement_id BIGINT NOT NULL,
    shop_id BIGINT NOT NULL,
    order_id BIGINT NOT NULL UNIQUE,
    order_completed_at TIMESTAMPTZ NOT NULL,
    paid_goods_amount_fen BIGINT NOT NULL CHECK (paid_goods_amount_fen >= 0),
    commission_rate_bps INTEGER NOT NULL CHECK (commission_rate_bps BETWEEN 0 AND 10000),
    commission_amount_fen BIGINT NOT NULL CHECK (commission_amount_fen >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (settlement_id, shop_id) REFERENCES plugin_l3dp_settlement(id, shop_id) ON DELETE RESTRICT,
    FOREIGN KEY (order_id, shop_id) REFERENCES plugin_l3dp_order(id, shop_id) ON DELETE RESTRICT,
    CHECK (commission_amount_fen = round(paid_goods_amount_fen::numeric * commission_rate_bps / 10000)::bigint)
);
COMMENT ON TABLE plugin_l3dp_settlement_item IS '结算订单明细；数据库保证同一订单不重复结算';
COMMENT ON COLUMN plugin_l3dp_settlement_item.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_settlement_item.settlement_id IS '所属商户周结单';
COMMENT ON COLUMN plugin_l3dp_settlement_item.shop_id IS '分佣商户，与结算单及订单必须一致';
COMMENT ON COLUMN plugin_l3dp_settlement_item.order_id IS '商业订单，一笔订单只允许进入一次商户结算';
COMMENT ON COLUMN plugin_l3dp_settlement_item.order_completed_at IS '订单完成时间快照，补结时保留原时刻';
COMMENT ON COLUMN plugin_l3dp_settlement_item.paid_goods_amount_fen IS '商品实付快照';
COMMENT ON COLUMN plugin_l3dp_settlement_item.commission_rate_bps IS '下单分佣比例快照';
COMMENT ON COLUMN plugin_l3dp_settlement_item.commission_amount_fen IS '本单佣金快照';
COMMENT ON COLUMN plugin_l3dp_settlement_item.created_at IS '创建时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_service_ticket (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ticket_no VARCHAR(40) NOT NULL UNIQUE,
    customer_id BIGINT NOT NULL REFERENCES plugin_l3dp_customer(id) ON DELETE RESTRICT,
    order_id BIGINT,
    kind VARCHAR(24) NOT NULL,
    title VARCHAR(128) NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'open',
    assigned_to VARCHAR(64),
    resolution TEXT NOT NULL DEFAULT '',
    resolved_at TIMESTAMPTZ,
    closed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (id, customer_id),
    FOREIGN KEY (order_id, customer_id) REFERENCES plugin_l3dp_order(id, customer_id) ON DELETE RESTRICT,
    CHECK (kind IN ('consultation','after_sale')),
    CHECK (kind <> 'after_sale' OR order_id IS NOT NULL),
    CHECK (status IN ('open','processing','resolved','closed'))
);
COMMENT ON TABLE plugin_l3dp_service_ticket IS '客服与售后统一工单；不引入退货或审核后退款';
COMMENT ON COLUMN plugin_l3dp_service_ticket.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_service_ticket.ticket_no IS '工单号';
COMMENT ON COLUMN plugin_l3dp_service_ticket.customer_id IS '客户';
COMMENT ON COLUMN plugin_l3dp_service_ticket.order_id IS '关联订单，普通咨询可空';
COMMENT ON COLUMN plugin_l3dp_service_ticket.kind IS 'consultation、after_sale';
COMMENT ON COLUMN plugin_l3dp_service_ticket.title IS '问题标题';
COMMENT ON COLUMN plugin_l3dp_service_ticket.status IS 'open、processing、resolved、closed';
COMMENT ON COLUMN plugin_l3dp_service_ticket.assigned_to IS '受理客服的宿主用户域标识';
COMMENT ON COLUMN plugin_l3dp_service_ticket.resolution IS '处理方案和结果，不执行退款或退货';
COMMENT ON COLUMN plugin_l3dp_service_ticket.resolved_at IS '解决时间';
COMMENT ON COLUMN plugin_l3dp_service_ticket.closed_at IS '关闭时间';
COMMENT ON COLUMN plugin_l3dp_service_ticket.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_service_ticket.updated_at IS '更新时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_service_message (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ticket_id BIGINT NOT NULL REFERENCES plugin_l3dp_service_ticket(id) ON DELETE RESTRICT,
    sender_type VARCHAR(16) NOT NULL,
    customer_id BIGINT REFERENCES plugin_l3dp_customer(id) ON DELETE RESTRICT,
    operator_id VARCHAR(64),
    content TEXT NOT NULL DEFAULT '',
    attachment_file_id VARCHAR(64),
    client_message_key VARCHAR(96) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (ticket_id, client_message_key),
    FOREIGN KEY (ticket_id, customer_id) REFERENCES plugin_l3dp_service_ticket(id, customer_id) ON DELETE RESTRICT,
    CHECK ((sender_type = 'customer' AND customer_id IS NOT NULL AND operator_id IS NULL) OR (sender_type = 'operator' AND customer_id IS NULL AND operator_id IS NOT NULL) OR (sender_type = 'system' AND customer_id IS NULL AND operator_id IS NULL)),
    CHECK (content <> '' OR attachment_file_id IS NOT NULL)
);
COMMENT ON TABLE plugin_l3dp_service_message IS '客服沟通流水；单条消息可附一个文件，多文件分条发送';
COMMENT ON COLUMN plugin_l3dp_service_message.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_service_message.ticket_id IS '工单';
COMMENT ON COLUMN plugin_l3dp_service_message.sender_type IS 'customer、operator、system';
COMMENT ON COLUMN plugin_l3dp_service_message.customer_id IS '客户发送者';
COMMENT ON COLUMN plugin_l3dp_service_message.operator_id IS '客服发送者宿主用户域标识';
COMMENT ON COLUMN plugin_l3dp_service_message.content IS '消息正文';
COMMENT ON COLUMN plugin_l3dp_service_message.attachment_file_id IS '官方filecap.FileID；附件上传下载复用文件中心，另校验工单可见性';
COMMENT ON COLUMN plugin_l3dp_service_message.client_message_key IS '发送方稳定消息幂等键';
COMMENT ON COLUMN plugin_l3dp_service_message.created_at IS '创建时间，由GoFrame维护';

CREATE TABLE IF NOT EXISTS plugin_l3dp_order_review (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id BIGINT NOT NULL UNIQUE,
    customer_id BIGINT NOT NULL REFERENCES plugin_l3dp_customer(id) ON DELETE RESTRICT,
    score SMALLINT NOT NULL CHECK (score BETWEEN 1 AND 5),
    content VARCHAR(2000) NOT NULL DEFAULT '',
    visibility VARCHAR(16) NOT NULL DEFAULT 'visible',
    reply VARCHAR(2000) NOT NULL DEFAULT '',
    replied_by VARCHAR(64),
    replied_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (order_id, customer_id) REFERENCES plugin_l3dp_order(id, customer_id) ON DELETE RESTRICT,
    CHECK (visibility IN ('visible','hidden'))
);
COMMENT ON TABLE plugin_l3dp_order_review IS '订单评价；保留原始内容，平台可隐藏违规评价';
COMMENT ON COLUMN plugin_l3dp_order_review.id IS '业务主键，自增；插入时不指定';
COMMENT ON COLUMN plugin_l3dp_order_review.order_id IS '已完成订单，一单一评价';
COMMENT ON COLUMN plugin_l3dp_order_review.customer_id IS '订单所属客户';
COMMENT ON COLUMN plugin_l3dp_order_review.score IS '评价评分，1至5';
COMMENT ON COLUMN plugin_l3dp_order_review.content IS '评价内容';
COMMENT ON COLUMN plugin_l3dp_order_review.visibility IS 'visible、hidden；不通过删除抹除评价';
COMMENT ON COLUMN plugin_l3dp_order_review.reply IS '平台回复';
COMMENT ON COLUMN plugin_l3dp_order_review.replied_by IS '回复人员宿主用户域标识';
COMMENT ON COLUMN plugin_l3dp_order_review.replied_at IS '回复时刻';
COMMENT ON COLUMN plugin_l3dp_order_review.created_at IS '创建时间，由GoFrame维护';
COMMENT ON COLUMN plugin_l3dp_order_review.updated_at IS '更新时间，由GoFrame维护';

CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_shop_status_time ON plugin_l3dp_shop (status, created_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_shop_user_shop_status ON plugin_l3dp_shop_user (shop_id, status, id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_factory_status_time ON plugin_l3dp_factory (status, created_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_material_listing ON plugin_l3dp_material (status, sort, id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_address_customer ON plugin_l3dp_address (customer_id, id DESC) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_plugin_l3dp_address_default ON plugin_l3dp_address (customer_id) WHERE is_default AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_model_customer_time ON plugin_l3dp_model (customer_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_model_parse ON plugin_l3dp_model (next_action_at, id) WHERE parse_status IN ('pending','processing');
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_customer_time ON plugin_l3dp_order (customer_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_shop_time ON plugin_l3dp_order (shop_id, created_at DESC, id DESC) WHERE shop_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_status_time ON plugin_l3dp_order (status, created_at, id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_created ON plugin_l3dp_order (created_at, id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_payment_expire ON plugin_l3dp_order (payment_expires_at, id) WHERE status = 'pending_payment';
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_weekly ON plugin_l3dp_order (shop_id, completed_at, id) WHERE status = 'completed' AND shop_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_item_order ON plugin_l3dp_order_item (order_id, id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_item_process ON plugin_l3dp_order_item (process_code, order_id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_event_timeline ON plugin_l3dp_order_event (order_id, created_at, id);
CREATE UNIQUE INDEX IF NOT EXISTS uk_plugin_l3dp_payment_live_order ON plugin_l3dp_payment (order_id) WHERE status IN ('created','waiting','unknown','success');
CREATE UNIQUE INDEX IF NOT EXISTS uk_plugin_l3dp_payment_provider_trade ON plugin_l3dp_payment (provider_trade_no) WHERE provider_trade_no IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_payment_order ON plugin_l3dp_payment (order_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_payment_paid ON plugin_l3dp_payment (status, paid_at, order_id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_refund_completed ON plugin_l3dp_refund (status, refunded_at, order_id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_payment_recovery ON plugin_l3dp_payment (next_action_at, id) WHERE status IN ('created','waiting','unknown');
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_refund_recovery ON plugin_l3dp_refund (next_action_at, id) WHERE status IN ('pending','processing','unknown','failed');
CREATE UNIQUE INDEX IF NOT EXISTS uk_plugin_l3dp_shipment_live_order ON plugin_l3dp_shipment (order_id) WHERE status <> 'cancelled';
CREATE UNIQUE INDEX IF NOT EXISTS uk_plugin_l3dp_shipment_carrier_order ON plugin_l3dp_shipment (carrier_product, carrier_order_no) WHERE carrier_order_no IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_shipment_tracking ON plugin_l3dp_shipment (tracking_no) WHERE tracking_no IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_shipment_workbench ON plugin_l3dp_shipment (status, created_at, id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_shipment_recovery ON plugin_l3dp_shipment (next_action_at, id) WHERE status IN ('created','unknown','ordered','picked_up','failed');
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_shipment_event_timeline ON plugin_l3dp_shipment_event (shipment_id, event_at, id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_settlement_shop_period ON plugin_l3dp_settlement (shop_id, period_end DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_settlement_unpaid ON plugin_l3dp_settlement (status, period_end, id) WHERE status <> 'paid';
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_settlement_item_header ON plugin_l3dp_settlement_item (settlement_id, id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_service_ticket_customer_time ON plugin_l3dp_service_ticket (customer_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_service_ticket_workbench ON plugin_l3dp_service_ticket (status, assigned_to, created_at, id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_service_ticket_order ON plugin_l3dp_service_ticket (order_id, id) WHERE order_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_service_message_timeline ON plugin_l3dp_service_message (ticket_id, created_at, id);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_review_customer_time ON plugin_l3dp_order_review (customer_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_customer_shop ON plugin_l3dp_customer (shop_id, id) WHERE shop_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_plugin_l3dp_order_factory_status ON plugin_l3dp_order (factory_id, status, created_at DESC, id DESC) WHERE factory_id IS NOT NULL;

CREATE OR REPLACE FUNCTION plugin_l3dp_guard_customer_shop()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.shop_id IS NOT NULL THEN
            RAISE EXCEPTION 'bound customer must be retained' USING ERRCODE = '23514';
        END IF;
        RETURN OLD;
    END IF;
    IF OLD.shop_id IS NOT NULL AND (NEW.shop_id IS DISTINCT FROM OLD.shop_id OR NEW.bound_at IS DISTINCT FROM OLD.bound_at) THEN
        RAISE EXCEPTION 'first shop binding is permanent' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS trg_plugin_l3dp_customer_shop ON plugin_l3dp_customer;
CREATE TRIGGER trg_plugin_l3dp_customer_shop
BEFORE UPDATE OF shop_id, bound_at OR DELETE ON plugin_l3dp_customer
FOR EACH ROW EXECUTE FUNCTION plugin_l3dp_guard_customer_shop();

-- 必要业务字典Seed；不写自增ID，不覆盖现有配置。
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '订单状态', 'l3dp_order_status', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_status', '待支付', 'pending_payment', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_status', '待审核', 'pending_review', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_status', '待生产', 'pending_production', 3, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_status', '生产中', 'producing', 4, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_status', '待发货', 'pending_shipment', 5, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_status', '已发货', 'shipped', 6, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_status', '已完成', 'completed', 7, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_status', '已取消', 'cancelled', 8, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_status', '退款中', 'refunding', 9, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_status', '已退款', 'refunded', 10, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '审图结果', 'l3dp_review_status', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_review_status', '待审核', 'pending', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_review_status', '通过', 'approved', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_review_status', '不通过', 'rejected', 3, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '资料状态', 'l3dp_record_status', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_record_status', '启用', 'active', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_record_status', '停用', 'disabled', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '解析状态', 'l3dp_parse_status', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_parse_status', '待解析', 'pending', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_parse_status', '解析中', 'processing', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_parse_status', '解析完成', 'ready', 3, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_parse_status', '解析失败', 'failed', 4, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '操作主体', 'l3dp_actor_type', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_actor_type', '客户', 'customer', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_actor_type', '管理人员', 'operator', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_actor_type', '系统', 'system', 3, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '支付状态', 'l3dp_payment_status', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_payment_status', '已创建', 'created', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_payment_status', '待支付', 'waiting', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_payment_status', '确认中', 'unknown', 3, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_payment_status', '成功', 'success', 4, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_payment_status', '已关闭', 'closed', 5, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_payment_status', '失败', 'failed', 6, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '退款原因', 'l3dp_refund_reason', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_refund_reason', '审图前取消', 'before_review_cancel', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_refund_reason', '审图不通过', 'review_rejected', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '退款状态', 'l3dp_refund_status', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_refund_status', '待退款', 'pending', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_refund_status', '退款中', 'processing', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_refund_status', '确认中', 'unknown', 3, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_refund_status', '成功', 'success', 4, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_refund_status', '失败', 'failed', 5, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '寄件状态', 'l3dp_shipment_status', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_status', '待下单', 'created', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_status', '确认中', 'unknown', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_status', '已预约', 'ordered', 3, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_status', '已揽收', 'picked_up', 4, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_status', '已签收', 'delivered', 5, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_status', '已取消', 'cancelled', 6, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_status', '失败', 'failed', 7, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '物流事件', 'l3dp_shipment_event', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_event', '已受理', 'accepted', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_event', '已揽收', 'picked_up', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_event', '运输中', 'in_transit', 3, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_event', '已签收', 'delivered', 4, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_event', '异常', 'exception', 5, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_shipment_event', '待识别轨迹', 'unknown', 6, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '结算状态', 'l3dp_settlement_status', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_settlement_status', '已生成', 'generated', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_settlement_status', '已核对', 'confirmed', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_settlement_status', '已打款', 'paid', 3, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '客服工单类型', 'l3dp_ticket_kind', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_ticket_kind', '咨询', 'consultation', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_ticket_kind', '售后', 'after_sale', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '客服工单状态', 'l3dp_ticket_status', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_ticket_status', '待处理', 'open', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_ticket_status', '处理中', 'processing', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_ticket_status', '已解决', 'resolved', 3, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_ticket_status', '已关闭', 'closed', 4, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '评价可见性', 'l3dp_review_visibility', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_review_visibility', '可见', 'visible', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_review_visibility', '隐藏', 'hidden', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '订单事件', 'l3dp_order_event', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '创建订单', 'created', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '支付成功', 'paid', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '审图通过', 'review_approved', 3, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '审图驳回', 'review_rejected', 4, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '未付款取消', 'cancelled', 5, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '未审申请退款', 'refund_requested', 6, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '退款完成', 'refunded', 7, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '派单', 'assigned', 8, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '开始生产', 'printing', 9, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '生产完成', 'ready', 10, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '已揽收发货', 'shipped', 11, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '物流签收', 'delivered', 12, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at) VALUES (0, 'l3dp_order_event', '订单完成', 'completed', 13, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
INSERT INTO sys_dict_type (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at) VALUES (0, '打印工艺', 'l3dp_print_process', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) ON CONFLICT (tenant_id, type) DO NOTHING;
