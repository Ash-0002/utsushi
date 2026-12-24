-- One image per colour, plus admin-only costing inputs (all money in paise).
ALTER TABLE product_variants ADD COLUMN image_url TEXT;
ALTER TABLE product_variants ADD COLUMN filament_price_per_kg_paise INTEGER
  CHECK (filament_price_per_kg_paise IS NULL OR filament_price_per_kg_paise >= 0);
ALTER TABLE products ADD COLUMN extra_cost_paise INTEGER NOT NULL DEFAULT 0
  CHECK (extra_cost_paise >= 0);
ALTER TABLE products ADD COLUMN filament_price_per_kg_paise INTEGER
  CHECK (filament_price_per_kg_paise IS NULL OR filament_price_per_kg_paise >= 0);

-- Admin-only costing settings. The electricity rate stays blank until the
-- owner enters it; 120 W is a typical printer draw.
INSERT INTO settings (key, value) VALUES
    ('electricity_rate_per_kwh_paise', ''),
    ('printer_power_watts',            '120')
ON CONFLICT (key) DO NOTHING;
