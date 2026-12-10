-- Add the confirmed SLM process without overwriting administrator-managed process data or material prices.
INSERT INTO sys_dict_data
    (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at)
VALUES
    (0, 'l3dp_print_process', 'SLM金属激光熔融', 'slm', 2, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
