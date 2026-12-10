CREATE TABLE categories (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        CITEXT      NOT NULL UNIQUE,
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    position    INTEGER     NOT NULL DEFAULT 0,
    is_active   BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TRIGGER categories_set_updated_at
    BEFORE UPDATE ON categories
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX categories_listing_idx ON categories (is_active, position);

CREATE TABLE products (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug               CITEXT        NOT NULL,
    category_id        UUID          REFERENCES categories(id) ON DELETE SET NULL,
    name               TEXT          NOT NULL,
    description        TEXT          NOT NULL DEFAULT '',
    material           TEXT          NOT NULL,
    layer_height_mm    NUMERIC(3,2)  NOT NULL,
    weight_g           INTEGER       NOT NULL,
    print_time_minutes INTEGER       NOT NULL,
    dimensions_mm      TEXT          NOT NULL DEFAULT '',
    heat_limit_c       INTEGER,
    price_paise        INTEGER       NOT NULL,
    compare_at_paise   INTEGER,
    lead_time_days     INTEGER       NOT NULL DEFAULT 5,
    is_made_to_order   BOOLEAN       NOT NULL DEFAULT TRUE,
    status             TEXT          NOT NULL DEFAULT 'draft',
    position           INTEGER       NOT NULL DEFAULT 0,
    created_at         TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ   NOT NULL DEFAULT now(),
    deleted_at         TIMESTAMPTZ,
    CONSTRAINT products_material_check CHECK (material IN ('PLA+', 'PETG', 'TPU')),
    CONSTRAINT products_status_check   CHECK (status IN ('draft', 'active', 'archived')),
    CONSTRAINT products_price_check    CHECK (price_paise >= 0),
    CONSTRAINT products_weight_check   CHECK (weight_g > 0),
    CONSTRAINT products_time_check     CHECK (print_time_minutes > 0),
    CONSTRAINT products_lead_check     CHECK (lead_time_days >= 0)
);

CREATE TRIGGER products_set_updated_at
    BEFORE UPDATE ON products
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- A slug is unique among live products; a deleted one frees its slug.
CREATE UNIQUE INDEX products_slug_live_idx
    ON products (slug) WHERE deleted_at IS NULL;
CREATE INDEX products_category_idx
    ON products (category_id, status, position) WHERE deleted_at IS NULL;
CREATE INDEX products_newest_idx
    ON products (status, created_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE product_variants (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id        UUID    NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    colour_name       TEXT    NOT NULL,
    colour_hex        TEXT    NOT NULL,
    sku               TEXT    UNIQUE,
    price_delta_paise INTEGER NOT NULL DEFAULT 0,
    is_available      BOOLEAN NOT NULL DEFAULT TRUE,
    position          INTEGER NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT variants_hex_check CHECK (colour_hex ~ '^#[0-9A-Fa-f]{6}$'),
    CONSTRAINT variants_unique_colour UNIQUE (product_id, colour_name)
);

CREATE TRIGGER product_variants_set_updated_at
    BEFORE UPDATE ON product_variants
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX product_variants_product_idx ON product_variants (product_id, position);

CREATE TABLE product_media (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id UUID    NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    url        TEXT    NOT NULL,
    alt        TEXT    NOT NULL DEFAULT '',
    kind       TEXT    NOT NULL DEFAULT 'plain',
    width      INTEGER,
    height     INTEGER,
    position   INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT media_kind_check
        CHECK (kind IN ('plain', 'in_use', 'in_hand', 'scale', 'macro'))
);

CREATE INDEX product_media_product_idx ON product_media (product_id, position);
