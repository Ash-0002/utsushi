DELETE FROM settings WHERE key IN ('electricity_rate_per_kwh_paise', 'printer_power_watts');
ALTER TABLE products DROP COLUMN IF EXISTS filament_price_per_kg_paise;
ALTER TABLE products DROP COLUMN IF EXISTS extra_cost_paise;
ALTER TABLE product_variants DROP COLUMN IF EXISTS filament_price_per_kg_paise;
ALTER TABLE product_variants DROP COLUMN IF EXISTS image_url;
