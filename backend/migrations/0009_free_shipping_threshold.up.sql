-- Free delivery now starts at ₹1,000 instead of ₹1,500. The owner asked for
-- the lower bar so the storefront can advertise it on every page.
--
-- This value is the single authority for the promise: order_service.go reads
-- free_shipping_threshold_paise when it prices an order, and the storefront
-- reads the same number through GET /api/v1/shop-config to write the banner.
-- Changing it here changes both at once, which is the point — a threshold
-- duplicated in the frontend copy would let the banner promise free delivery
-- that checkout then charges for.
--
-- Written as an upsert rather than a bare UPDATE so it is idempotent and so a
-- database that somehow lacks the 0006 seed row still ends up correct.
INSERT INTO settings (key, value) VALUES
    ('free_shipping_threshold_paise', '100000')
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value;
