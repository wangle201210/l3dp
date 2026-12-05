-- Keep directly seeded settlement fixtures consistent with the production reservation marker.
-- Repeated mock loading preserves already reserved orders and immutable statement items.
UPDATE plugin_l3dp_order AS o SET settlement_id = i.settlement_id
    FROM plugin_l3dp_settlement_item AS i
    WHERE i.order_id = o.id AND o.settlement_id IS NULL;
