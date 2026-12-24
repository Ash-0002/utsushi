DROP INDEX IF EXISTS idx_orders_related_order;
DROP INDEX IF EXISTS idx_orders_source;

ALTER TABLE orders
    DROP CONSTRAINT IF EXISTS orders_relation_not_self_check,
    DROP CONSTRAINT IF EXISTS orders_relation_pair_check,
    DROP CONSTRAINT IF EXISTS orders_relation_kind_check,
    DROP CONSTRAINT IF EXISTS orders_source_check;

ALTER TABLE orders
    DROP COLUMN IF EXISTS relation_kind,
    DROP COLUMN IF EXISTS related_order_id,
    DROP COLUMN IF EXISTS source;

ALTER TABLE order_items
    DROP COLUMN IF EXISTS is_done;
