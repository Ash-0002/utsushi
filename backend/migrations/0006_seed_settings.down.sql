DELETE FROM settings WHERE key IN (
    'whatsapp_number','flat_shipping_paise','free_shipping_threshold_paise',
    'dispatch_days_min','dispatch_days_max','shop_announcement','accepting_orders'
);
