-- The platform's cancellation request is an internal event, never an SF tracking milestone.
INSERT INTO sys_dict_data
    (tenant_id, dict_type, label, value, sort, status, is_builtin, created_at, updated_at)
VALUES
    (0, 'l3dp_shipment_event', '已申请取消寄件', 'cancel_requested', 7, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (tenant_id, dict_type, value) DO NOTHING;
