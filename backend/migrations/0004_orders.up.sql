-- Human-readable order numbers: UTS-00041
CREATE SEQUENCE order_number_seq START 1;

CREATE OR REPLACE FUNCTION next_order_number() RETURNS TEXT AS $$
BEGIN
    RETURN 'UTS-' || lpad(nextval('order_number_seq')::TEXT, 5, '0');
END;
$$ LANGUAGE plpgsql;

CREATE TABLE orders (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_number    TEXT        NOT NULL UNIQUE DEFAULT next_order_number(),
    customer_name   TEXT        NOT NULL,
    phone           TEXT        NOT NULL,
    email           TEXT,
    address_line1   TEXT        NOT NULL,
    address_line2   TEXT,
    city            TEXT        NOT NULL,
    state           TEXT        NOT NULL,
    pincode         TEXT        NOT NULL,
    subtotal_paise  INTEGER     NOT NULL,
    shipping_paise  INTEGER     NOT NULL DEFAULT 0,
    total_paise     INTEGER     NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'received',
    payment_status  TEXT        NOT NULL DEFAULT 'pending',
    payment_method  TEXT        NOT NULL DEFAULT 'upi_manual',
    payment_ref     TEXT,
    channel         TEXT        NOT NULL DEFAULT 'whatsapp',
    customer_note   TEXT,
    admin_note      TEXT,
    dispatch_by     DATE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT orders_status_check CHECK (status IN
        ('received','queued','printing','packed','shipped','delivered','cancelled')),
    CONSTRAINT orders_payment_status_check CHECK (payment_status IN
        ('pending','paid','refunded','failed')),
    CONSTRAINT orders_payment_method_check CHECK (payment_method IN
        ('upi_manual','razorpay','cod')),
    CONSTRAINT orders_channel_check CHECK (channel IN ('whatsapp','web')),
    CONSTRAINT orders_pincode_check CHECK (pincode ~ '^[1-9][0-9]{5}$'),
    CONSTRAINT orders_phone_check   CHECK (phone ~ '^[0-9]{10,15}$'),
    CONSTRAINT orders_total_check   CHECK (total_paise = subtotal_paise + shipping_paise),
    CONSTRAINT orders_amounts_check CHECK (subtotal_paise >= 0 AND shipping_paise >= 0)
);

CREATE TRIGGER orders_set_updated_at
    BEFORE UPDATE ON orders
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX orders_queue_idx    ON orders (status, created_at DESC);
CREATE INDEX orders_customer_idx ON orders (phone, created_at DESC);
CREATE INDEX orders_payment_idx  ON orders (payment_status, created_at DESC);

CREATE TABLE order_items (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id              UUID    NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    product_id            UUID    REFERENCES products(id) ON DELETE SET NULL,
    variant_id            UUID    REFERENCES product_variants(id) ON DELETE SET NULL,
    product_name_snapshot TEXT    NOT NULL,
    colour_snapshot       TEXT,
    material_snapshot     TEXT,
    unit_price_paise      INTEGER NOT NULL,
    quantity              INTEGER NOT NULL,
    line_total_paise      INTEGER NOT NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT order_items_qty_check  CHECK (quantity > 0),
    CONSTRAINT order_items_line_check CHECK (line_total_paise = unit_price_paise * quantity)
);

CREATE INDEX order_items_order_idx ON order_items (order_id);

-- Append-only status history. The only audit log we keep.
CREATE TABLE order_events (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id    UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    from_status TEXT,
    to_status   TEXT NOT NULL,
    note        TEXT,
    created_by  UUID REFERENCES admin_users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX order_events_order_idx ON order_events (order_id, created_at);
