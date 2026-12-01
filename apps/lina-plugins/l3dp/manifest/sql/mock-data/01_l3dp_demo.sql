-- Local demonstration fixtures only. Do not apply this file to production.
-- 本地演示数据，与001中的DDL和必要Seed分离；名称和外部编号明确标注演示。
-- 第一阶段可独立执行：仅新增3商户、3工厂、6材料，不创建账号、客户或几何模型。
-- 准备人员随后用官方API为l3dp_demo_customer_1/2/3确认注册并绑定对应商户，真实上传并解析模型。
-- 第二次执行时，后续交易段只使用已注册、已正确绑定客户下ready且已归档的真实模型；缺少前置即跳过。
-- 受控Mock例外：只读sys_user.username来解析已有宿主账号对应的客户；不写宿主表、不复制认证或文件中心。
-- 所有自增主键均由数据库生成，关联通过稳定业务编码解析；不UPDATE/DELETE/TRUNCATE既有记录。
-- 所有可恢复的外部请求均使用DEMO编号和2099年next_action_at；不创建真实支付、退款或顺丰请求。
-- 中文单语言演示；复用现有fdm/sla/sls字典，不在此文件写宿主字典、系统配置、锁、通知或通用任务。

BEGIN;

INSERT INTO plugin_l3dp_shop
    (code, name, contact_name, contact_phone, address, commission_rate_bps, payee_snapshot, status)
VALUES
    ('L3DP_DEMO_SHOP_1', '演示·校园创客店', '演示·林店长', '13800000101', '演示·深圳市南山区大学路1号', 1000, '{"demo":true,"note":"演示收款资料，不可真实打款"}'::jsonb, 'active'),
    ('L3DP_DEMO_SHOP_2', '演示·智造图文店', '演示·周店长', '13800000102', '演示·深圳市宝安区创意路2号', 1000, '{"demo":true,"note":"演示收款资料，不可真实打款"}'::jsonb, 'active'),
    ('L3DP_DEMO_SHOP_3', '演示·工程服务店', '演示·陈店长', '13800000103', '演示·广州市天河区科创路3号', 1000, '{"demo":true,"note":"演示收款资料，不可真实打款"}'::jsonb, 'active')
ON CONFLICT (code) DO NOTHING;

INSERT INTO plugin_l3dp_factory
    (code, name, contact_name, contact_phone, province, city, district, address, supported_process_codes, max_concurrent_orders, status, remark)
VALUES
    ('L3DP_DEMO_FACTORY_1', '演示·深圳精密制造工厂', '演示·赵工', '13800000201', '广东省', '深圳市', '宝安区', '演示·智造园A栋', '["fdm","sla"]'::jsonb, 12, 'active', '演示工厂，展示树脂与塑料打印排产；不可真实叫件。'),
    ('L3DP_DEMO_FACTORY_2', '演示·广州尼龙打印中心', '演示·钱工', '13800000202', '广东省', '广州市', '黄埔区', '演示·科创园B栋', '["sls","fdm"]'::jsonb, 8, 'active', '演示工厂，展示尼龙及功能件生产负载；不可真实叫件。'),
    ('L3DP_DEMO_FACTORY_3', '演示·东莞综合打样工厂', '演示·孙工', '13800000203', '广东省', '东莞市', '松山湖', '演示·研发园C栋', '["fdm","sla","sls"]'::jsonb, 20, 'active', '演示工厂，展示整单多工艺候选；不可真实叫件。')
ON CONFLICT (code) DO NOTHING;

INSERT INTO plugin_l3dp_material
    (code, name, process_code, color, description, density_g_cm3, price_per_gram_fen, pricing_params, sort, status)
VALUES
    ('L3DP_DEMO_MATERIAL_1', '演示·PLA标准白', 'fdm', '白色', '演示材料，适合外观模型与教学样件。', 1.240000, 20.000000, '{"weightFactor":"1"}'::jsonb, 10, 'active'),
    ('L3DP_DEMO_MATERIAL_2', '演示·PETG透明蓝', 'fdm', '透明蓝', '演示材料，适合结构验证与功能外壳。', 1.270000, 28.000000, '{"weightFactor":"1"}'::jsonb, 20, 'active'),
    ('L3DP_DEMO_MATERIAL_3', '演示·ABS工程黑', 'fdm', '黑色', '演示材料，适合工程结构打样。', 1.050000, 26.000000, '{"weightFactor":"1"}'::jsonb, 30, 'active'),
    ('L3DP_DEMO_MATERIAL_4', '演示·高精度光敏树脂', 'sla', '浅灰', '演示材料，适合高精度外观与装配验证。', 1.100000, 36.000000, '{"weightFactor":"1"}'::jsonb, 40, 'active'),
    ('L3DP_DEMO_MATERIAL_5', '演示·韧性光敏树脂', 'sla', '乳白', '演示材料，适合需要韧性的装配样件。', 1.120000, 45.000000, '{"weightFactor":"1"}'::jsonb, 50, 'active'),
    ('L3DP_DEMO_MATERIAL_6', '演示·PA12尼龙', 'sls', '本白', '演示材料，适合轻量化与耐用功能件。', 1.010000, 55.000000, '{"weightFactor":"1"}'::jsonb, 60, 'active')
ON CONFLICT (code) DO NOTHING;

COMMIT;

-- 第一阶段到此完整可执行；交易演示段在真实客户、永久归属和归档模型就绪后生效。

-- 第二阶段：所有交易关联真实客户与归档模型，第一阶段缺少这些前置时本段自然插入0行。
-- 本地本次历史费用快照：官方API已保存version=9，每件开机300分、demo_polish250分、运费800分、加急1500分。
-- 这些值仅描述本次演示成交，不是部署默认价，不读写sys_config；后续报价仍由真实计价服务计算。
-- sys_user的只读Mock查找同时解析现有admin作为审图、客服、打款操作人，不硬编码其自增ID。
BEGIN;

WITH plan(seq, customer_no, material_no, quantity, status, days_ago, signed) AS (
    VALUES
        (1, 1, 1, 1, 'pending_review', 0, FALSE),
        (2, 2, 4, 2, 'pending_production', 0, FALSE),
        (3, 3, 6, 1, 'producing', 0, FALSE),
        (4, 1, 2, 3, 'pending_shipment', 1, FALSE),
        (5, 2, 4, 1, 'shipped', 1, FALSE),
        (6, 3, 6, 2, 'shipped', 1, TRUE),
        (7, 1, 1, 1, 'completed', 1, TRUE),
        (8, 2, 4, 2, 'completed', 2, TRUE),
        (9, 3, 2, 1, 'refunded', 2, FALSE),
        (10, 1, 1, 1, 'refunding', 2, FALSE),
        (11, 2, 4, 1, 'cancelled', 3, FALSE),
        (12, 3, 6, 2, 'pending_payment', 3, FALSE),
        (13, 1, 3, 2, 'completed', 3, TRUE),
        (14, 2, 5, 1, 'completed', 4, TRUE),
        (15, 3, 6, 1, 'refunded', 4, FALSE),
        (16, 1, 1, 3, 'pending_production', 4, FALSE),
        (17, 2, 4, 1, 'completed', 5, TRUE),
        (18, 3, 6, 2, 'completed', 5, TRUE),
        (19, 1, 2, 1, 'pending_review', 5, FALSE),
        (20, 2, 4, 3, 'completed', 6, TRUE),
        (21, 3, 6, 1, 'completed', 6, TRUE),
        (22, 1, 3, 1, 'pending_payment', 0, FALSE),
        (23, 2, 1, 2, 'cancelled', 0, FALSE),
        (24, 3, 5, 2, 'producing', 0, FALSE),
        (25, 1, 1, 2, 'completed', NULL, TRUE),
        (26, 1, 2, 1, 'completed', NULL, TRUE),
        (27, 2, 4, 2, 'completed', NULL, TRUE),
        (28, 2, 5, 1, 'completed', NULL, TRUE),
        (29, 3, 6, 2, 'completed', NULL, TRUE),
        (30, 3, 3, 1, 'completed', NULL, TRUE),
        (31, 1, 3, 1, 'refunded', 0, FALSE)
), clock AS (
    SELECT date_trunc('day', CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai') AS today,
           date_trunc('week', CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai') AS week_start
), buyers AS (
    SELECT n.number, c.id AS customer_id, c.shop_id,
           CASE n.number WHEN 1 THEN '演示·林同学' WHEN 2 THEN '演示·周工程师' ELSE '演示·陈老师' END AS receiver_name
    FROM generate_series(1, 3) AS n(number)
    JOIN sys_user u ON u.username = 'l3dp_demo_customer_' || n.number::text AND u.tenant_id = 0 AND u.deleted_at IS NULL
    JOIN plugin_l3dp_customer c ON c.host_user_id = u.id::text AND c.registered_at IS NOT NULL
    JOIN plugin_l3dp_shop s ON s.id = c.shop_id AND s.code = 'L3DP_DEMO_SHOP_' || n.number::text AND s.deleted_at IS NULL
), models AS (
    SELECT DISTINCT ON (m.customer_id) m.*
    FROM plugin_l3dp_model m
    JOIN buyers b ON b.customer_id = m.customer_id
    WHERE m.parse_status = 'ready' AND m.archived_at IS NOT NULL AND m.archive_storage_path <> ''
      AND m.base_metrics->>'watertight' = 'true' AND (m.base_metrics->>'volumeCm3')::numeric > 0
    ORDER BY m.customer_id, m.id
), mock_operator AS (
    SELECT id::text AS host_id FROM sys_user
    WHERE username = 'admin' AND tenant_id = 0 AND deleted_at IS NULL
    ORDER BY id LIMIT 1
), selections AS (
    SELECT p.*, b.customer_id, b.shop_id, b.receiver_name, op.host_id,
           m.base_metrics, mat.density_g_cm3, mat.price_per_gram_fen,
           COALESCE(mat.pricing_params->>'weightFactor', '1')::numeric AS factor,
           CASE WHEN p.material_no = 6 THEN 2 WHEN p.customer_no = 3 THEN 3 ELSE 1 END AS factory_no,
           ('L3DP_DEMO_ORDER_' || lpad(p.seq::text, 3, '0')) AS order_no,
           ((CASE WHEN p.days_ago IS NULL THEN clock.week_start - INTERVAL '2 days'
                  ELSE clock.today - p.days_ago * INTERVAL '1 day' END) + INTERVAL '8 hours') AT TIME ZONE 'Asia/Shanghai' AS placed_at,
           CASE WHEN p.seq % 3 = 0 THEN 250 ELSE 0 END::bigint AS post_unit,
           CASE WHEN p.seq % 4 = 0 THEN 1500 ELSE 0 END::bigint AS rush,
           p.status NOT IN ('pending_payment', 'cancelled') AS is_paid,
           p.status IN ('pending_production', 'producing', 'pending_shipment', 'shipped', 'completed') AS is_approved
    FROM plan p
    JOIN buyers b ON b.number = p.customer_no
    JOIN models m ON m.customer_id = b.customer_id
    JOIN plugin_l3dp_material mat ON mat.code = 'L3DP_DEMO_MATERIAL_' || p.material_no::text AND mat.deleted_at IS NULL
    CROSS JOIN clock CROSS JOIN mock_operator op
), prices AS (
    SELECT selections.*, round((base_metrics->>'volumeCm3')::numeric * density_g_cm3 * factor, 6) AS weight_g
    FROM selections
), amounts AS (
    SELECT prices.*, round(weight_g * price_per_gram_fen)::bigint AS material_unit,
           round(weight_g * price_per_gram_fen)::bigint + 300 + post_unit AS unit_fen
    FROM prices
)
INSERT INTO plugin_l3dp_order
    (order_no, customer_id, shop_id, factory_id, assigned_at, production_started_at, production_finished_at,
     status, review_status, reviewed_by, reviewed_at, review_note, receiver_snapshot,
     goods_amount_fen, shipping_amount_fen, rush_amount_fen, pricing_snapshot, total_amount_fen,
     paid_amount_fen, paid_goods_amount_fen, commission_rate_bps, commission_amount_fen,
     idempotency_key, request_hash, paid_at, payment_expires_at, delivered_at, completed_at,
     cancelled_at, refunded_at, remark, created_at, updated_at)
SELECT a.order_no, a.customer_id, a.shop_id,
       CASE WHEN a.is_approved AND a.seq <> 2 THEN f.id END,
       CASE WHEN a.is_approved AND a.seq <> 2 THEN a.placed_at + INTERVAL '45 minutes' END,
       CASE WHEN a.status IN ('producing', 'pending_shipment', 'shipped', 'completed') THEN a.placed_at + INTERVAL '1 hour' END,
       CASE WHEN a.status IN ('pending_shipment', 'shipped', 'completed') THEN a.placed_at + INTERVAL '2 hours' END,
       a.status, CASE WHEN a.is_approved THEN 'approved' WHEN a.seq = 9 THEN 'rejected' ELSE 'pending' END,
       CASE WHEN a.is_approved OR a.seq = 9 THEN a.host_id END,
       CASE WHEN a.is_approved OR a.seq = 9 THEN a.placed_at + INTERVAL '30 minutes' END,
       CASE WHEN a.seq = 9 THEN '演示·客户提交版本与需求不一致，审核驳回并全额退款。'
            WHEN a.is_approved THEN '演示·模型规格已确认，进入平台工厂协调流程。' ELSE '' END,
       jsonb_build_object('name', a.receiver_name, 'phone', '1380000030' || a.customer_no::text,
           'province', '广东省', 'city', CASE WHEN a.customer_no = 3 THEN '广州市' ELSE '深圳市' END,
           'district', CASE WHEN a.customer_no = 3 THEN '天河区' ELSE '南山区' END,
           'address', '演示·科创路' || a.customer_no::text || '号（仅本地演示，不可真实发货）'),
       a.unit_fen * a.quantity, 800, a.rush,
       jsonb_build_object('demo', TRUE, 'policyVersion', 9, 'expedited', a.rush > 0,
           'materialGoodsAmountFen', a.material_unit * a.quantity, 'startFeeFen', 300 * a.quantity,
           'postProcessFen', a.post_unit * a.quantity, 'shippingAmountFen', 800, 'rushAmountFen', a.rush,
           'goodsAmountFen', a.unit_fen * a.quantity, 'totalAmountFen', a.unit_fen * a.quantity + 800 + a.rush),
       a.unit_fen * a.quantity + 800 + a.rush,
       CASE WHEN a.is_paid THEN a.unit_fen * a.quantity + 800 + a.rush ELSE 0 END,
       CASE WHEN a.is_paid THEN a.unit_fen * a.quantity ELSE 0 END, 1000,
       CASE WHEN a.is_paid THEN round(a.unit_fen * a.quantity * 0.1)::bigint ELSE 0 END,
       a.order_no, md5(a.order_no) || md5(a.order_no || '/local-demo'),
       CASE WHEN a.is_paid THEN a.placed_at + INTERVAL '15 minutes' END, NULL,
       CASE WHEN a.signed THEN a.placed_at + INTERVAL '4 hours' END,
       CASE WHEN a.status = 'completed' THEN a.placed_at + INTERVAL '5 hours' END,
       CASE WHEN a.status = 'cancelled' THEN a.placed_at + INTERVAL '20 minutes' END,
       CASE WHEN a.status = 'refunded' THEN a.placed_at + INTERVAL '3 hours' END,
       '演示·本地样例第' || a.seq::text || '单；无真实支付、生产或物流。', a.placed_at,
       a.placed_at + CASE WHEN a.status = 'completed' THEN INTERVAL '5 hours' WHEN a.status = 'refunded' THEN INTERVAL '3 hours'
           WHEN a.status = 'cancelled' THEN INTERVAL '20 minutes' WHEN a.signed THEN INTERVAL '4 hours'
           WHEN a.status = 'shipped' THEN INTERVAL '2 hours 20 minutes' WHEN a.status = 'pending_shipment' THEN INTERVAL '2 hours'
           WHEN a.status = 'producing' THEN INTERVAL '1 hour' WHEN a.status = 'pending_production' AND a.seq <> 2 THEN INTERVAL '45 minutes'
           WHEN a.status = 'pending_production' THEN INTERVAL '30 minutes' WHEN a.status = 'refunding' THEN INTERVAL '40 minutes'
           WHEN a.is_paid THEN INTERVAL '15 minutes' ELSE INTERVAL '0 minutes' END
FROM amounts a
JOIN plugin_l3dp_factory f ON f.code = 'L3DP_DEMO_FACTORY_' || a.factory_no::text AND f.deleted_at IS NULL
ON CONFLICT (order_no) DO NOTHING;

-- 明细从真实模型指标与本订单已冻结费用构造；不写模型、不复制原件、不手填体积。
WITH orders AS (
    SELECT o.*, substring(o.order_no FROM '[0-9]+$')::integer AS seq
    FROM plugin_l3dp_order o
    WHERE o.order_no ~ '^L3DP_DEMO_ORDER_[0-9]{3}$'
      AND o.request_hash = md5(o.order_no) || md5(o.order_no || '/local-demo')
), selections AS (
    SELECT o.*, m.id AS model_id, m.sha256, m.parse_version, m.base_metrics,
           mat.id AS material_id, mat.code AS material_code, mat.name AS material_name,
           mat.process_code, mat.color, mat.image_file_id, mat.density_g_cm3, mat.price_per_gram_fen,
           mat.version AS material_version, COALESCE(mat.pricing_params->>'weightFactor', '1') AS factor,
           CASE o.seq WHEN 2 THEN 2 WHEN 4 THEN 3 WHEN 6 THEN 2 WHEN 8 THEN 2 WHEN 12 THEN 2 WHEN 13 THEN 2
               WHEN 16 THEN 3 WHEN 18 THEN 2 WHEN 20 THEN 3 WHEN 23 THEN 2 WHEN 24 THEN 2 WHEN 25 THEN 2
               WHEN 27 THEN 2 WHEN 29 THEN 2 ELSE 1 END AS quantity
    FROM orders o
    JOIN LATERAL (
        SELECT candidate.* FROM plugin_l3dp_model candidate
        WHERE candidate.customer_id = o.customer_id AND candidate.parse_status = 'ready'
          AND candidate.archived_at IS NOT NULL AND candidate.archive_storage_path <> ''
        ORDER BY candidate.id LIMIT 1
    ) m ON TRUE
    JOIN plugin_l3dp_material mat ON mat.code = 'L3DP_DEMO_MATERIAL_' ||
        CASE o.seq WHEN 1 THEN '1' WHEN 2 THEN '4' WHEN 3 THEN '6' WHEN 4 THEN '2' WHEN 5 THEN '4'
            WHEN 6 THEN '6' WHEN 7 THEN '1' WHEN 8 THEN '4' WHEN 9 THEN '2' WHEN 10 THEN '1' WHEN 11 THEN '4'
            WHEN 12 THEN '6' WHEN 13 THEN '3' WHEN 14 THEN '5' WHEN 15 THEN '6' WHEN 16 THEN '1' WHEN 17 THEN '4'
            WHEN 18 THEN '6' WHEN 19 THEN '2' WHEN 20 THEN '4' WHEN 21 THEN '6' WHEN 22 THEN '3' WHEN 23 THEN '1'
            WHEN 24 THEN '5' WHEN 25 THEN '1' WHEN 26 THEN '2' WHEN 27 THEN '4' WHEN 28 THEN '5' WHEN 29 THEN '6' ELSE '3' END
)
INSERT INTO plugin_l3dp_order_item
    (order_id, model_id, material_id, process_code, material_snapshot, quantity, print_spec,
     estimated_weight_g, unit_amount_fen, goods_amount_fen, pricing_snapshot, created_at)
SELECT s.id, s.model_id, s.material_id, s.process_code,
       jsonb_build_object('id', s.material_id, 'code', s.material_code, 'name', s.material_name,
           'processCode', s.process_code, 'color', s.color, 'imageFileId', COALESCE(s.image_file_id, ''),
           'densityGCm3', s.density_g_cm3::text, 'pricePerGramFen', s.price_per_gram_fen::text,
           'weightFactor', s.factor, 'version', s.material_version),
       s.quantity,
       jsonb_build_object('schemaVersion', 1, 'modelId', s.model_id, 'sha256', s.sha256,
           'parseVersion', s.parse_version, 'metrics', s.base_metrics),
       round((s.base_metrics->>'volumeCm3')::numeric * s.density_g_cm3 * s.factor::numeric, 6),
       s.goods_amount_fen / s.quantity, s.goods_amount_fen,
       jsonb_build_object('demo', TRUE, 'volumeCm3', s.base_metrics->>'volumeCm3', 'densityGCm3', s.density_g_cm3::text,
           'weightFactor', s.factor, 'estimatedWeightG', round((s.base_metrics->>'volumeCm3')::numeric * s.density_g_cm3 * s.factor::numeric, 6)::text,
           'pricePerGramFen', s.price_per_gram_fen::text, 'unitAmountFen', s.goods_amount_fen / s.quantity,
           'quantity', s.quantity, 'goodsAmountFen', s.goods_amount_fen, 'rounding', 'half_up_fen',
           'policyVersion', (s.pricing_snapshot->>'policyVersion')::bigint,
           'materialUnitAmountFen', (s.pricing_snapshot->>'materialGoodsAmountFen')::bigint / s.quantity,
           'startFeeFen', (s.pricing_snapshot->>'startFeeFen')::bigint,
           'postProcessFen', (s.pricing_snapshot->>'postProcessFen')::bigint,
           'postProcesses', CASE WHEN (s.pricing_snapshot->>'postProcessFen')::bigint > 0 THEN
               jsonb_build_array(jsonb_build_object('code', 'demo_polish', 'name', '演示·精细打磨',
                   'unitAmountFen', 250, 'amountFen', (s.pricing_snapshot->>'postProcessFen')::bigint)) ELSE '[]'::jsonb END),
       s.created_at
FROM selections s
WHERE NOT EXISTS (SELECT 1 FROM plugin_l3dp_order_item old WHERE old.order_id = s.id);

-- DEMO支付数据只展示本地资金状态，绝不表示已收到微信真实款项。
INSERT INTO plugin_l3dp_payment
    (order_id, payment_no, provider_trade_no, amount_fen, status, prepay_reference, last_error,
     next_action_at, paid_at, closed_at, created_at, updated_at)
SELECT o.id, 'DEMO_PAY_' || o.order_no,
       CASE WHEN o.paid_at IS NOT NULL THEN 'DEMO_WX_TRANSACTION_' || o.order_no END,
       o.total_amount_fen,
       CASE WHEN o.status = 'cancelled' THEN 'closed' WHEN o.paid_at IS NOT NULL THEN 'success' ELSE 'waiting' END,
       'DEMO_PREPAY_NOT_VALID', '演示记录，无真实资金，不可向第三方重试。', TIMESTAMPTZ '2099-01-01 00:00:00+08',
       o.paid_at, CASE WHEN o.status = 'cancelled' THEN o.cancelled_at END, o.created_at, o.created_at
FROM plugin_l3dp_order o
WHERE o.order_no ~ '^L3DP_DEMO_ORDER_[0-9]{3}$'
  AND o.request_hash = md5(o.order_no) || md5(o.order_no || '/local-demo')
ON CONFLICT (payment_no) DO NOTHING;

INSERT INTO plugin_l3dp_refund
    (order_id, payment_id, refund_no, provider_refund_no, amount_fen, reason_type, reason, status,
     refunded_at, last_error, next_action_at, created_at, updated_at)
SELECT o.id, p.id, 'DEMO_REFUND_' || o.order_no,
       CASE WHEN o.status = 'refunded' THEN 'DEMO_WX_REFUND_' || o.order_no END,
       o.total_amount_fen, CASE WHEN o.review_status = 'rejected' THEN 'review_rejected' ELSE 'before_review_cancel' END,
       '演示·审核驳回或未审取消全额退款，无真实资金操作。',
       CASE WHEN o.status = 'refunded' THEN 'success' ELSE 'processing' END,
       o.refunded_at, '演示记录，不可向第三方重试。', TIMESTAMPTZ '2099-01-01 00:00:00+08',
       o.created_at + INTERVAL '40 minutes', o.created_at + INTERVAL '40 minutes'
FROM plugin_l3dp_order o
JOIN plugin_l3dp_payment p ON p.order_id = o.id AND p.payment_no = 'DEMO_PAY_' || o.order_no AND p.status = 'success'
WHERE o.order_no ~ '^L3DP_DEMO_ORDER_[0-9]{3}$' AND o.status IN ('refunding', 'refunded')
  AND o.request_hash = md5(o.order_no) || md5(o.order_no || '/local-demo')
ON CONFLICT (order_id) DO NOTHING;

INSERT INTO plugin_l3dp_shipment
    (order_id, factory_id, request_no, carrier_product, carrier_order_no, tracking_no,
     sender_snapshot, receiver_snapshot, package_snapshot, pickup_start_at, pickup_end_at,
     status, handed_over_at, picked_up_at, delivered_at, last_error, next_action_at, created_at, updated_at)
SELECT o.id, f.id, 'DEMO_SHIPMENT_' || o.order_no, '1', 'DEMO_SF_ORDER_' || o.order_no, 'DEMO_SF_TRACK_' || o.order_no,
       jsonb_build_object('name', f.contact_name, 'phone', f.contact_phone, 'province', f.province,
           'city', f.city, 'district', f.district, 'address', f.address), o.receiver_snapshot,
       jsonb_build_object('weightKg', (i.estimated_weight_g * i.quantity / 1000)::text, 'parcelQty', 1, 'cargoName', '演示·3D打印模型'),
       o.production_finished_at + INTERVAL '10 minutes', o.production_finished_at + INTERVAL '1 hour',
       CASE WHEN o.status = 'pending_shipment' THEN 'ordered' WHEN o.delivered_at IS NOT NULL THEN 'delivered' ELSE 'picked_up' END,
       CASE WHEN o.status <> 'pending_shipment' THEN o.production_finished_at + INTERVAL '10 minutes' END,
       CASE WHEN o.status <> 'pending_shipment' THEN o.production_finished_at + INTERVAL '20 minutes' END,
       o.delivered_at, '演示物流编号，不对应真实承运商，不可发起第三方操作。', TIMESTAMPTZ '2099-01-01 00:00:00+08',
       o.production_finished_at, o.production_finished_at
FROM plugin_l3dp_order o
JOIN plugin_l3dp_factory f ON f.id = o.factory_id
JOIN plugin_l3dp_order_item i ON i.order_id = o.id
WHERE o.order_no ~ '^L3DP_DEMO_ORDER_[0-9]{3}$' AND o.status IN ('pending_shipment', 'shipped', 'completed')
  AND o.request_hash = md5(o.order_no) || md5(o.order_no || '/local-demo')
ON CONFLICT (request_no) DO NOTHING;

INSERT INTO plugin_l3dp_shipment_event (shipment_id, source, source_event_key, event_type, event_at, description, payload)
SELECT s.id, 'sf', e.key, e.kind, e.occurred_at, e.note, '{"demo":true,"carrierCode":"DEMO"}'::jsonb
FROM plugin_l3dp_shipment s
CROSS JOIN LATERAL (VALUES
    ('DEMO_ORDERED', 'unknown', s.created_at, '演示·平台预约工厂取件，未联系真实承运商。'),
    ('DEMO_PICKED_UP', 'picked_up', s.picked_up_at, '演示·已揽收，显示物流跟踪效果。'),
    ('DEMO_DELIVERED', 'delivered', s.delivered_at, '演示·已签收，仍需客户或平台确认完成。')
) AS e(key, kind, occurred_at, note)
WHERE s.request_no ~ '^DEMO_SHIPMENT_L3DP_DEMO_ORDER_[0-9]{3}$' AND e.occurred_at IS NOT NULL
ON CONFLICT (shipment_id, source, source_event_key) DO NOTHING;

-- 时间线展示上述演示状态；从不伪造认证回调或宿主用户上下文。
INSERT INTO plugin_l3dp_order_event
    (order_id, event_key, event_type, from_status, to_status, actor_type, customer_id, operator_id, note, detail, created_at)
SELECT o.id, e.key, e.kind, e.from_state, e.to_state, e.actor,
       CASE WHEN e.actor = 'customer' THEN o.customer_id END,
       CASE WHEN e.actor = 'operator' THEN o.reviewed_by END,
       e.note, '{"demo":true}'::jsonb, e.occurred_at
FROM plugin_l3dp_order o
LEFT JOIN plugin_l3dp_shipment s ON s.order_id = o.id AND s.request_no = 'DEMO_SHIPMENT_' || o.order_no
CROSS JOIN LATERAL (VALUES
    ('DEMO_CREATED', 'created', '', 'pending_payment', 'customer', o.created_at, '演示·客户确认规格与报价后下单。'),
    ('DEMO_PAID', 'paid', 'pending_payment', 'pending_review', 'system', o.paid_at, '演示·收款成功状态示例，无真实资金。'),
    ('DEMO_APPROVED', 'review_approved', 'pending_review', 'pending_production', 'operator', CASE WHEN o.review_status = 'approved' THEN o.reviewed_at END, '演示·平台审核通过。'),
    ('DEMO_REJECTED', 'review_rejected', 'pending_review', 'refunding', 'operator', CASE WHEN o.review_status = 'rejected' THEN o.reviewed_at END, '演示·平台驳回，转全额退款。'),
    ('DEMO_REFUND_REQUESTED', 'refund_requested', 'pending_review', 'refunding', 'customer', CASE WHEN o.status IN ('refunding', 'refunded') AND o.review_status = 'pending' THEN o.created_at + INTERVAL '40 minutes' END, '演示·审图前申请全额退款。'),
    ('DEMO_ASSIGNED', 'assigned', 'pending_production', 'pending_production', 'operator', o.assigned_at, '演示·平台分配合作工厂。'),
    ('DEMO_PRINTING', 'printing', 'pending_production', 'producing', 'operator', o.production_started_at, '演示·工厂开始生产。'),
    ('DEMO_READY', 'ready', 'producing', 'pending_shipment', 'operator', o.production_finished_at, '演示·生产完成，等待平台物流履约。'),
    ('DEMO_SHIPPED', 'shipped', 'pending_shipment', 'shipped', 'system', s.picked_up_at, '演示·实际揽收状态示例，无真实承运商请求。'),
    ('DEMO_DELIVERED', 'delivered', 'shipped', 'shipped', 'system', o.delivered_at, '演示·签收后仍等待明确确认。'),
    ('DEMO_COMPLETED', 'completed', 'shipped', 'completed', 'customer', o.completed_at, '演示·客户确认完成，进入周结候选。'),
    ('DEMO_CANCELLED', 'cancelled', 'pending_payment', 'cancelled', 'customer', o.cancelled_at, '演示·未付款取消，不产生退款。'),
    ('DEMO_REFUNDED', 'refunded', 'refunding', 'refunded', 'system', o.refunded_at, '演示·全额退款状态示例。')
) AS e(key, kind, from_state, to_state, actor, occurred_at, note)
WHERE o.order_no ~ '^L3DP_DEMO_ORDER_[0-9]{3}$' AND e.occurred_at IS NOT NULL
  AND o.request_hash = md5(o.order_no) || md5(o.order_no || '/local-demo')
ON CONFLICT (order_id, event_key) DO NOTHING;

-- 六笔历史已完成订单属于刚结束的自然周；每店两笔，三店分别展示已生成、已核对、已打款。
WITH batches AS (
    SELECT o.shop_id, s.code, s.payee_snapshot,
           date_trunc('week', MIN(o.completed_at) AT TIME ZONE 'Asia/Shanghai')::date AS period_start,
           COUNT(*)::integer AS order_count, SUM(o.paid_goods_amount_fen)::bigint AS goods,
           SUM(o.commission_amount_fen)::bigint AS commission
    FROM plugin_l3dp_order o JOIN plugin_l3dp_shop s ON s.id = o.shop_id
    WHERE o.order_no IN ('L3DP_DEMO_ORDER_025', 'L3DP_DEMO_ORDER_026', 'L3DP_DEMO_ORDER_027', 'L3DP_DEMO_ORDER_028', 'L3DP_DEMO_ORDER_029', 'L3DP_DEMO_ORDER_030')
      AND o.status = 'completed' AND o.request_hash = md5(o.order_no) || md5(o.order_no || '/local-demo')
    GROUP BY o.shop_id, s.code, s.payee_snapshot
), mock_operator AS (
    SELECT id::text AS host_id FROM sys_user WHERE username = 'admin' AND tenant_id = 0 AND deleted_at IS NULL ORDER BY id LIMIT 1
)
INSERT INTO plugin_l3dp_settlement
    (settlement_no, shop_id, period_start, period_end, cutoff_at, order_count, goods_amount_fen, commission_amount_fen,
     payee_snapshot, status, confirmed_at, paid_at, paid_by, payment_reference, created_at, updated_at)
SELECT 'L3DP_DEMO_SETTLEMENT_' || right(b.code, 1), b.shop_id, b.period_start, b.period_start + 7,
       (b.period_start + 7)::timestamp AT TIME ZONE 'Asia/Shanghai', b.order_count, b.goods, b.commission, b.payee_snapshot,
       CASE right(b.code, 1) WHEN '1' THEN 'generated' WHEN '2' THEN 'confirmed' ELSE 'paid' END,
       CASE WHEN right(b.code, 1) <> '1' THEN ((b.period_start + 7)::timestamp AT TIME ZONE 'Asia/Shanghai') + INTERVAL '10 hours' END,
       CASE WHEN right(b.code, 1) = '3' THEN ((b.period_start + 7)::timestamp AT TIME ZONE 'Asia/Shanghai') + INTERVAL '14 hours' END,
       CASE WHEN right(b.code, 1) = '3' THEN op.host_id END,
       CASE WHEN right(b.code, 1) = '3' THEN 'DEMO_BANK_REFERENCE_NOT_PAID' ELSE '' END,
       ((b.period_start + 7)::timestamp AT TIME ZONE 'Asia/Shanghai') + INTERVAL '8 hours',
       ((b.period_start + 7)::timestamp AT TIME ZONE 'Asia/Shanghai') + INTERVAL '14 hours'
FROM batches b CROSS JOIN mock_operator op
ON CONFLICT DO NOTHING;

INSERT INTO plugin_l3dp_settlement_item
    (settlement_id, shop_id, order_id, order_completed_at, paid_goods_amount_fen, commission_rate_bps, commission_amount_fen)
SELECT s.id, o.shop_id, o.id, o.completed_at, o.paid_goods_amount_fen, o.commission_rate_bps, o.commission_amount_fen
FROM plugin_l3dp_order o JOIN plugin_l3dp_shop shop ON shop.id = o.shop_id
JOIN plugin_l3dp_settlement s ON s.shop_id = o.shop_id AND s.settlement_no = 'L3DP_DEMO_SETTLEMENT_' || right(shop.code, 1)
WHERE o.order_no IN ('L3DP_DEMO_ORDER_025', 'L3DP_DEMO_ORDER_026', 'L3DP_DEMO_ORDER_027', 'L3DP_DEMO_ORDER_028', 'L3DP_DEMO_ORDER_029', 'L3DP_DEMO_ORDER_030')
  AND o.status = 'completed' AND o.completed_at < s.cutoff_at
  AND o.request_hash = md5(o.order_no) || md5(o.order_no || '/local-demo')
ON CONFLICT (order_id) DO NOTHING;

WITH plan(number, order_no, kind, title, status, resolution) AS (
    VALUES
        (1, 'L3DP_DEMO_ORDER_001', 'consultation', '演示·PLA与树脂材料如何选择', 'open', ''),
        (2, 'L3DP_DEMO_ORDER_007', 'after_sale', '演示·模型边缘后处理咨询', 'processing', ''),
        (3, 'L3DP_DEMO_ORDER_027', 'after_sale', '演示·装配样件使用建议', 'resolved', '演示·已提供装配建议，不涉及退货或审核后退款。'),
        (4, 'L3DP_DEMO_ORDER_029', 'consultation', '演示·尼龙材料与后续下单咨询', 'closed', '演示·已说明材料特性与下单流程。')
), mock_operator AS (
    SELECT id::text AS host_id FROM sys_user WHERE username = 'admin' AND tenant_id = 0 AND deleted_at IS NULL ORDER BY id LIMIT 1
)
INSERT INTO plugin_l3dp_service_ticket
    (ticket_no, customer_id, order_id, kind, title, status, assigned_to, resolution, resolved_at, closed_at, created_at, updated_at)
SELECT 'L3DP_DEMO_TICKET_' || lpad(p.number::text, 3, '0'), o.customer_id, o.id, p.kind, p.title, p.status,
       CASE WHEN p.status <> 'open' THEN op.host_id END, p.resolution,
       CASE WHEN p.status IN ('resolved', 'closed') THEN LEAST(CURRENT_TIMESTAMP, o.created_at + INTERVAL '2 days 5 hours') END,
       CASE WHEN p.status = 'closed' THEN LEAST(CURRENT_TIMESTAMP, o.created_at + INTERVAL '2 days 6 hours') END,
       LEAST(CURRENT_TIMESTAMP, CASE WHEN p.status = 'open' THEN o.created_at + INTERVAL '1 hour' ELSE COALESCE(o.completed_at, o.created_at) + INTERVAL '1 hour' END),
       LEAST(CURRENT_TIMESTAMP, CASE WHEN p.status = 'open' THEN o.created_at + INTERVAL '2 hours'
            WHEN p.status = 'processing' THEN COALESCE(o.completed_at, o.created_at) + INTERVAL '2 hours'
            ELSE o.created_at + INTERVAL '2 days 6 hours' END)
FROM plan p JOIN plugin_l3dp_order o ON o.order_no = p.order_no
CROSS JOIN mock_operator op
WHERE o.request_hash = md5(o.order_no) || md5(o.order_no || '/local-demo')
ON CONFLICT (ticket_no) DO NOTHING;

INSERT INTO plugin_l3dp_service_message
    (ticket_id, sender_type, customer_id, operator_id, content, client_message_key, created_at)
SELECT t.id, msg.sender,
       CASE WHEN msg.sender = 'customer' THEN t.customer_id END,
       CASE WHEN msg.sender = 'operator' THEN op.host_id END,
       msg.content, msg.key, LEAST(CURRENT_TIMESTAMP, t.created_at + msg.delay)
FROM plugin_l3dp_service_ticket t
CROSS JOIN (SELECT id::text AS host_id FROM sys_user WHERE username = 'admin' AND tenant_id = 0 AND deleted_at IS NULL ORDER BY id LIMIT 1) op
CROSS JOIN (VALUES
    ('DEMO_CUSTOMER_1', 'customer', '演示·您好，希望了解模型材料与制作安排。', INTERVAL '0 minutes'),
    ('DEMO_OPERATOR_1', 'operator', '演示·您好，平台会结合模型和材料确认制作方案，审核后进入工厂协调。', INTERVAL '30 minutes'),
    ('DEMO_CUSTOMER_2', 'customer', '演示·收到，谢谢说明，我会按页面进度跟进。', INTERVAL '1 hour')
) AS msg(key, sender, content, delay)
WHERE t.ticket_no IN ('L3DP_DEMO_TICKET_001', 'L3DP_DEMO_TICKET_002', 'L3DP_DEMO_TICKET_003', 'L3DP_DEMO_TICKET_004')
ON CONFLICT (ticket_id, client_message_key) DO NOTHING;

WITH plan(order_no, score, content, visibility, reply) AS (
    VALUES
        ('L3DP_DEMO_ORDER_007', 5, '演示·尺寸和表面效果适合课程原型展示。', 'visible', '演示·感谢反馈，后续可在材料页选择不同工艺。'),
        ('L3DP_DEMO_ORDER_008', 4, '演示·装配验证顺利，希望继续尝试不同材料。', 'visible', ''),
        ('L3DP_DEMO_ORDER_025', 5, '演示·这是历史已完成订单评价，供列表和详情展示。', 'visible', '演示·感谢支持，订单已纳入对应自然周结算。'),
        ('L3DP_DEMO_ORDER_029', 3, '演示·这是一条隐藏评价示例，不代表真实投诉。', 'hidden', '')
), mock_operator AS (
    SELECT id::text AS host_id FROM sys_user WHERE username = 'admin' AND tenant_id = 0 AND deleted_at IS NULL ORDER BY id LIMIT 1
)
INSERT INTO plugin_l3dp_order_review
    (order_id, customer_id, score, content, visibility, reply, replied_by, replied_at, created_at, updated_at)
SELECT o.id, o.customer_id, p.score, p.content, p.visibility, p.reply,
       CASE WHEN p.reply <> '' THEN op.host_id END,
       CASE WHEN p.reply <> '' THEN o.completed_at + INTERVAL '4 hours' END,
       o.completed_at + INTERVAL '3 hours', o.completed_at + INTERVAL '4 hours'
FROM plan p JOIN plugin_l3dp_order o ON o.order_no = p.order_no CROSS JOIN mock_operator op
WHERE o.status = 'completed' AND o.request_hash = md5(o.order_no) || md5(o.order_no || '/local-demo')
ON CONFLICT (order_id) DO NOTHING;

COMMIT;
