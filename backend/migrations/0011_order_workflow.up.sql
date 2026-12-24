-- Order workflow: production checklist, order source tag, linked returns/replacements.

ALTER TABLE order_items
    ADD COLUMN is_done BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE orders
    ADD COLUMN source TEXT NOT NULL DEFAULT 'website',
    ADD COLUMN related_order_id UUID REFERENCES orders(id) ON DELETE SET NULL,
    ADD COLUMN relation_kind TEXT;

UPDATE orders SET source = 'whatsapp' WHERE channel = 'whatsapp';
UPDATE orders SET source = 'website' WHERE channel = 'web';

ALTER TABLE orders
    ADD CONSTRAINT orders_source_check
        CHECK (char_length(source) BETWEEN 1 AND 30 AND source ~ '^[a-z0-9 -]+$'),
    ADD CONSTRAINT orders_relation_kind_check
        CHECK (relation_kind IS NULL OR relation_kind IN ('return', 'replacement', 'issue')),
    ADD CONSTRAINT orders_relation_pair_check
        CHECK ((related_order_id IS NULL) = (relation_kind IS NULL)),
    ADD CONSTRAINT orders_relation_not_self_check
        CHECK (related_order_id IS NULL OR related_order_id <> id);

CREATE INDEX idx_orders_source ON orders (source);
CREATE INDEX idx_orders_related_order ON orders (related_order_id) WHERE related_order_id IS NOT NULL;
