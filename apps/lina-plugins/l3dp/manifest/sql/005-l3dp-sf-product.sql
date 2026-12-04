-- Standard SF products for the native appointment selector. Preserve operator settings.
INSERT INTO sys_dict_type
    (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at)
VALUES
    (0, '顺丰产品', 'l3dp_sf_product', 1, 1, FALSE, '预约取件使用的顺丰产品编码', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (tenant_id, type) DO NOTHING;

INSERT INTO sys_dict_data
    (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at)
VALUES
    (0, 'l3dp_sf_product', '顺丰标快', '2', 0, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (0, 'l3dp_sf_product', '顺丰特快', '1', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
