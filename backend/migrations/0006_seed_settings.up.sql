INSERT INTO settings (key, value) VALUES
    ('whatsapp_number',               ''),
    ('flat_shipping_paise',           '6000'),
    ('free_shipping_threshold_paise', '150000'),
    ('dispatch_days_min',             '3'),
    ('dispatch_days_max',             '5'),
    ('shop_announcement',             'PRINT QUEUE OPEN'),
    ('accepting_orders',              'true')
ON CONFLICT (key) DO NOTHING;
