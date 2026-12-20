-- Two owner-managed features that were hard-coded or missing.
--
--   instagram_posts   the "From the studio" strip on the home page. The owner
--                     adds a cover image and the link to a reel or post.
--   promo_codes       discount codes typed at checkout.
--
-- Money is integer paise throughout, as everywhere else. A promo's `value` is
-- a whole percent when kind = 'percent' and paise when kind = 'flat'.

CREATE TABLE instagram_posts (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- A full https URL (an R2 upload) or a path under /public such as /reels/a.webp.
    image_url   TEXT        NOT NULL,
    -- The reel or post the picture links to.
    link_url    TEXT        NOT NULL,
    caption     TEXT,
    position    INTEGER     NOT NULL DEFAULT 0,
    is_active   BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT instagram_posts_image_check   CHECK (char_length(image_url) BETWEEN 1 AND 600),
    CONSTRAINT instagram_posts_link_check    CHECK (link_url ~ '^https://'),
    CONSTRAINT instagram_posts_caption_check CHECK (caption IS NULL OR char_length(caption) <= 120)
);

CREATE INDEX instagram_posts_order_idx ON instagram_posts (position, created_at) WHERE is_active;

CREATE TRIGGER instagram_posts_set_updated_at
    BEFORE UPDATE ON instagram_posts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE promo_codes (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Stored upper case; the service upper-cases whatever a customer types.
    code                TEXT        NOT NULL UNIQUE,
    description         TEXT,
    kind                TEXT        NOT NULL,
    value               INTEGER     NOT NULL,
    -- Cap on a percent discount, so 20% off cannot be ₹4,000 off a big order.
    max_discount_paise  INTEGER,
    -- Judged on the subtotal before the discount.
    min_subtotal_paise  INTEGER     NOT NULL DEFAULT 0,
    starts_at           TIMESTAMPTZ,
    expires_at          TIMESTAMPTZ,
    max_uses            INTEGER,
    used_count          INTEGER     NOT NULL DEFAULT 0,
    one_per_phone       BOOLEAN     NOT NULL DEFAULT TRUE,
    is_active           BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT promo_codes_code_check    CHECK (code ~ '^[A-Z0-9_-]{3,20}$'),
    CONSTRAINT promo_codes_kind_check    CHECK (kind IN ('percent','flat')),
    CONSTRAINT promo_codes_value_check   CHECK (value > 0 AND (kind <> 'percent' OR value <= 100)),
    CONSTRAINT promo_codes_cap_check     CHECK (max_discount_paise IS NULL OR (kind = 'percent' AND max_discount_paise > 0)),
    CONSTRAINT promo_codes_min_check     CHECK (min_subtotal_paise >= 0),
    CONSTRAINT promo_codes_window_check  CHECK (starts_at IS NULL OR expires_at IS NULL OR expires_at > starts_at),
    CONSTRAINT promo_codes_uses_check    CHECK (max_uses IS NULL OR max_uses > 0),
    -- The database refuses to let a limited code be used past its limit even
    -- if the application has a bug.
    CONSTRAINT promo_codes_used_check    CHECK (used_count >= 0 AND (max_uses IS NULL OR used_count <= max_uses))
);

CREATE TRIGGER promo_codes_set_updated_at
    BEFORE UPDATE ON promo_codes
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- One row per order that used a code. It is what makes "once per phone number"
-- enforceable: phone_key is the buyer's number for a one-per-phone code and
-- NULL otherwise, and the partial unique index below rejects a second use by
-- the same number even when two orders arrive in the same millisecond.
CREATE TABLE promo_redemptions (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    promo_id        UUID        NOT NULL REFERENCES promo_codes(id) ON DELETE RESTRICT,
    order_id        UUID        NOT NULL UNIQUE REFERENCES orders(id) ON DELETE CASCADE,
    phone_key       TEXT,
    discount_paise  INTEGER     NOT NULL CHECK (discount_paise > 0),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX promo_redemptions_one_per_phone_idx
    ON promo_redemptions (promo_id, phone_key) WHERE phone_key IS NOT NULL;

-- The order keeps its own record of what was applied. If the code is later
-- edited or switched off, last month's invoice must not change.
ALTER TABLE orders
    ADD COLUMN discount_paise INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN promo_code     TEXT;

ALTER TABLE orders
    DROP CONSTRAINT orders_total_check,
    DROP CONSTRAINT orders_amounts_check;

ALTER TABLE orders
    ADD CONSTRAINT orders_amounts_check CHECK (
        subtotal_paise >= 0 AND shipping_paise >= 0
        AND discount_paise >= 0 AND discount_paise <= subtotal_paise),
    ADD CONSTRAINT orders_total_check CHECK (
        total_paise = subtotal_paise - discount_paise + shipping_paise);
