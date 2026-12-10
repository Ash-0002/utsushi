CREATE SEQUENCE quote_reference_seq START 1;

CREATE OR REPLACE FUNCTION next_quote_reference() RETURNS TEXT AS $$
BEGIN
    RETURN 'Q-' || lpad(nextval('quote_reference_seq')::TEXT, 4, '0');
END;
$$ LANGUAGE plpgsql;

CREATE TABLE quote_requests (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reference          TEXT        NOT NULL UNIQUE DEFAULT next_quote_reference(),
    name               TEXT        NOT NULL,
    phone              TEXT        NOT NULL,
    email              TEXT,
    description        TEXT        NOT NULL DEFAULT '',
    material           TEXT        NOT NULL DEFAULT 'unsure',
    colour_name        TEXT,
    finish             TEXT        NOT NULL DEFAULT 'standard',
    quantity           INTEGER     NOT NULL DEFAULT 1,
    needed_by          DATE,
    file_url           TEXT,
    file_name          TEXT,
    file_size_bytes    BIGINT,
    reference_image_urls TEXT[]    NOT NULL DEFAULT '{}',
    status             TEXT        NOT NULL DEFAULT 'new',
    quoted_price_paise INTEGER,
    admin_note         TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT quotes_material_check CHECK (material IN ('PLA+','PETG','TPU','unsure')),
    CONSTRAINT quotes_finish_check   CHECK (finish IN ('draft','standard','fine')),
    CONSTRAINT quotes_status_check   CHECK (status IN ('new','quoted','accepted','declined','expired')),
    CONSTRAINT quotes_qty_check      CHECK (quantity > 0),
    CONSTRAINT quotes_phone_check    CHECK (phone ~ '^[0-9]{10,15}$'),
    CONSTRAINT quotes_body_check     CHECK (description <> '' OR file_url IS NOT NULL)
);

CREATE TRIGGER quote_requests_set_updated_at
    BEFORE UPDATE ON quote_requests
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX quote_requests_queue_idx ON quote_requests (status, created_at DESC);

-- Values that must change without a deploy.
CREATE TABLE settings (
    key        TEXT PRIMARY KEY,
    value      TEXT        NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TRIGGER settings_set_updated_at
    BEFORE UPDATE ON settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
