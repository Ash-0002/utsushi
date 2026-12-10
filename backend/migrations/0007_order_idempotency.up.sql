-- A double-tapped checkout button on a flaky 4G connection must produce one
-- order, not two. The key is supplied by the client in an Idempotency-Key
-- header; a repeat returns the order that already exists.
ALTER TABLE orders ADD COLUMN idempotency_key TEXT;

CREATE UNIQUE INDEX orders_idempotency_key_idx
    ON orders (idempotency_key) WHERE idempotency_key IS NOT NULL;
