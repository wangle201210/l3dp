-- An exception retires one picked-up replacement only. The original parcel remains immutable.
ALTER TABLE plugin_l3dp_shipment DROP CONSTRAINT IF EXISTS plugin_l3dp_shipment_status_check;
ALTER TABLE plugin_l3dp_shipment ADD CONSTRAINT plugin_l3dp_shipment_status_check CHECK (
    status IN ('created','unknown','ordered','picked_up','delivered','cancelled','failed')
    OR (status='exception' AND ticket_id IS NOT NULL AND picked_up_at IS NOT NULL AND delivered_at IS NULL)
);
DROP INDEX IF EXISTS plugin_l3dp_shipment_live_ticket;
CREATE UNIQUE INDEX plugin_l3dp_shipment_live_ticket ON plugin_l3dp_shipment(ticket_id)
    WHERE ticket_id IS NOT NULL AND status NOT IN ('cancelled','exception');
CREATE INDEX IF NOT EXISTS plugin_l3dp_message_customer_unread ON plugin_l3dp_service_message(ticket_id,id)
    WHERE sender_type='customer';
INSERT INTO sys_dict_data (tenant_id,dict_type,label,value,sort,status,is_builtin,created_at,updated_at) VALUES
 (0,'l3dp_after_sale_state','异常关闭','stopped',6,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 (0,'l3dp_shipment_status','补寄异常','exception',8,1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
 ON CONFLICT (tenant_id,dict_type,value) DO NOTHING;
