-- Back to the ₹1,500 bar seeded in 0006_seed_settings.up.sql.
INSERT INTO settings (key, value) VALUES
    ('free_shipping_threshold_paise', '150000')
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value;
