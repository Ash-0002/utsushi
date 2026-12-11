-- Manual UPI is the whole of phase 1 payment (PAYMENTS.md). The payee details
-- belong in settings, not in the environment: the owner changes a VPA from the
-- admin screen without a deploy, and the storefront reads them through
-- GET /api/v1/shop-config.
--
-- Seeded empty on purpose. An empty upi_vpa yields an empty upiUri, exactly as
-- an empty whatsapp_number yields an empty whatsappUrl, so the checkout screen
-- degrades to showing the order number instead of a broken deep link.
INSERT INTO settings (key, value) VALUES
    ('upi_vpa',        ''),
    ('upi_payee_name', '')
ON CONFLICT (key) DO NOTHING;
