-- Keep directly seeded settlement fixtures consistent with the production reservation marker.
-- Repeated mock loading preserves already reserved orders and immutable statement items.
-- The settlement_id IS NULL guard is the existence check that keeps this fixture write idempotent; it must run
-- after 01 because statements reference orders, so 01 cannot set the marker while inserting orders.
UPDATE plugin_l3dp_order AS o SET settlement_id = i.settlement_id
    FROM plugin_l3dp_settlement_item AS i
    WHERE i.order_id = o.id AND o.settlement_id IS NULL;
