-- A manually entered estimate never replaces the actual SF pickup or delivery facts.
ALTER TABLE plugin_l3dp_order ADD COLUMN IF NOT EXISTS expected_ship_at TIMESTAMPTZ;
COMMENT ON COLUMN plugin_l3dp_order.expected_ship_at IS '平台预计发货截止时间，未填写或已清空时为空';

INSERT INTO sys_dict_data (tenant_id,dict_type,label,value,sort,status,is_builtin,created_at,updated_at)
VALUES (0,'l3dp_order_event','更新预计发货时间','expected_shipment',20,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
ON CONFLICT (tenant_id,dict_type,value) DO NOTHING;
