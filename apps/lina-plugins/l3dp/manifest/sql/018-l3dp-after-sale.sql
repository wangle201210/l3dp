-- Preserve the original payment, delivery and completion facts. Reserve printed quantities under the order lock.
ALTER TABLE plugin_l3dp_order_item ADD COLUMN IF NOT EXISTS after_sale_quantity INTEGER NOT NULL DEFAULT 0 CHECK (after_sale_quantity BETWEEN 0 AND quantity);
COMMENT ON COLUMN plugin_l3dp_order_item.after_sale_quantity IS '申请中或已获准的受损件数，驳回释放';
ALTER TABLE plugin_l3dp_service_ticket
    ADD COLUMN IF NOT EXISTS after_sale_type VARCHAR(16) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS after_sale_state VARCHAR(16) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS after_sale_items JSONB NOT NULL DEFAULT '[]',
    ADD COLUMN IF NOT EXISTS approved_by VARCHAR(64);
COMMENT ON COLUMN plugin_l3dp_service_ticket.after_sale_type IS '受损件处理方式，仅补印';
COMMENT ON COLUMN plugin_l3dp_service_ticket.after_sale_state IS '受损件售后进度，独立于普通沟通';
COMMENT ON COLUMN plugin_l3dp_service_ticket.after_sale_items IS '受损件原成交明细与申请数量';
COMMENT ON COLUMN plugin_l3dp_service_ticket.approved_by IS '实际审核人宿主标识';
ALTER TABLE plugin_l3dp_service_ticket DROP CONSTRAINT IF EXISTS plugin_l3dp_ticket_remedy;
ALTER TABLE plugin_l3dp_service_ticket ADD CONSTRAINT plugin_l3dp_ticket_remedy CHECK (
    (after_sale_type='' AND after_sale_state='' AND after_sale_items='[]')
    OR (kind='after_sale' AND order_id IS NOT NULL AND jsonb_array_length(after_sale_items) BETWEEN 1 AND 100
        AND after_sale_type='reprint'
        AND ((after_sale_state='pending' AND status='open') OR (after_sale_state IN ('approved','ready') AND status='processing')
            OR (after_sale_state IN ('done','rejected') AND status='closed'))));
CREATE UNIQUE INDEX IF NOT EXISTS plugin_l3dp_ticket_active_claim ON plugin_l3dp_service_ticket(order_id)
    WHERE after_sale_state IN ('pending','approved','ready');
CREATE UNIQUE INDEX IF NOT EXISTS plugin_l3dp_ticket_order_pair ON plugin_l3dp_service_ticket(id,order_id);

ALTER TABLE plugin_l3dp_shipment ADD COLUMN IF NOT EXISTS ticket_id BIGINT;
COMMENT ON COLUMN plugin_l3dp_shipment.ticket_id IS '补印工单，原始发货为空';
ALTER TABLE plugin_l3dp_shipment DROP CONSTRAINT IF EXISTS plugin_l3dp_shipment_ticket_order;
ALTER TABLE plugin_l3dp_shipment ADD CONSTRAINT plugin_l3dp_shipment_ticket_order FOREIGN KEY(ticket_id,order_id) REFERENCES plugin_l3dp_service_ticket(id,order_id);
DROP INDEX IF EXISTS uk_plugin_l3dp_shipment_live_order;
CREATE UNIQUE INDEX IF NOT EXISTS uk_plugin_l3dp_shipment_live_order ON plugin_l3dp_shipment(order_id) WHERE status <> 'cancelled' AND ticket_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS plugin_l3dp_shipment_live_ticket ON plugin_l3dp_shipment(ticket_id) WHERE status <> 'cancelled' AND ticket_id IS NOT NULL;

INSERT INTO sys_dict_type (tenant_id,name,type,status,is_builtin,allow_tenant_override,remark,created_at,updated_at) VALUES
 (0,'受损件售后方式','l3dp_after_sale_type',1,1,FALSE,'l3dp业务字典',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 (0,'受损件售后进度','l3dp_after_sale_state',1,1,FALSE,'l3dp业务字典',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
 ON CONFLICT (tenant_id,type) DO NOTHING;
INSERT INTO sys_dict_data (tenant_id,dict_type,label,value,sort,status,is_builtin,created_at,updated_at) VALUES
 (0,'l3dp_after_sale_type','免费补印','reprint',2,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 (0,'l3dp_after_sale_state','待审核','pending',1,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 (0,'l3dp_after_sale_state','已通过','approved',2,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 (0,'l3dp_after_sale_state','补寄中','ready',3,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 (0,'l3dp_after_sale_state','已完成','done',4,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 (0,'l3dp_after_sale_state','已驳回','rejected',5,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
 ON CONFLICT (tenant_id,dict_type,value) DO NOTHING;
