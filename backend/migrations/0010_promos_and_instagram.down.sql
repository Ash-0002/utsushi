-- Fails, by design, if any order has a discount: putting the old total check
-- back would make that order invalid. Cancel or edit those orders first.
ALTER TABLE orders
    DROP CONSTRAINT orders_total_check,
    DROP CONSTRAINT orders_amounts_check;

ALTER TABLE orders
    ADD CONSTRAINT orders_amounts_check CHECK (subtotal_paise >= 0 AND shipping_paise >= 0),
    ADD CONSTRAINT orders_total_check   CHECK (total_paise = subtotal_paise + shipping_paise);

ALTER TABLE orders
    DROP COLUMN promo_code,
    DROP COLUMN discount_paise;

DROP TABLE promo_redemptions;
DROP TABLE promo_codes;
DROP TABLE instagram_posts;
