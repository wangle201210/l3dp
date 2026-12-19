-- Time-bounded work lookups. Existing status/creation index covers painting.
CREATE INDEX IF NOT EXISTS plugin_l3dp_alert_paid_time ON plugin_l3dp_order(paid_at DESC, id DESC)
    WHERE status='pending_review';
CREATE INDEX IF NOT EXISTS plugin_l3dp_alert_ticket_time ON plugin_l3dp_service_ticket(after_sale_type, created_at DESC, id DESC)
    WHERE status='open';
INSERT INTO sys_dict_type (tenant_id,name,type,status,is_builtin,allow_tenant_override,remark,created_at,updated_at) VALUES
 (0,'工作人员微信提醒','l3dp_staff_alert_kind',1,1,FALSE,'l3dp业务字典',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
 ON CONFLICT (tenant_id,type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id,dict_type,label,value,sort,status,is_builtin,created_at,updated_at) VALUES
 (0,'l3dp_staff_alert_kind','待上色报价','painting',1,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 (0,'l3dp_staff_alert_kind','支付成功待审图','paid',2,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 (0,'l3dp_staff_alert_kind','新客服咨询','consultation',3,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 (0,'l3dp_staff_alert_kind','受损件补印申请','reprint',4,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
 ON CONFLICT (tenant_id,dict_type,value) DO NOTHING;
