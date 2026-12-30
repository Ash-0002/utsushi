-- Undo PayU payments. Orders that were created for PayU go back to the manual
-- UPI method so the older constraint can be put back without failing.

DROP TABLE IF EXISTS payment_attempts;

UPDATE orders SET payment_method = 'upi_manual' WHERE payment_method = 'payu';

ALTER TABLE orders DROP CONSTRAINT orders_payment_method_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_method_check
    CHECK (payment_method IN ('upi_manual', 'razorpay', 'cod'));
