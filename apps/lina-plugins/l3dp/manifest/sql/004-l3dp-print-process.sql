-- Printing processes are required by material/factory forms and order filters.
-- Preserve existing administrator-maintained labels, ordering and enabled states.
INSERT INTO sys_dict_type
    (tenant_id, name, type, status, is_builtin, allow_tenant_override, remark, created_at, updated_at)
VALUES
    (0, '打印工艺', 'l3dp_print_process', 1, 1, FALSE, 'l3dp业务字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (tenant_id, type) DO NOTHING;

INSERT INTO sys_dict_data
    (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at)
VALUES
    (0, 'l3dp_print_process', 'FDM熔融沉积', 'fdm', 0, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (0, 'l3dp_print_process', 'SLA光固化', 'sla', 1, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (0, 'l3dp_print_process', 'SLS尼龙烧结', 'sls', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
