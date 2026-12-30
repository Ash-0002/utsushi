-- PayU online payments.
--
-- Two changes:
--
-- 1. orders.payment_method may now be 'payu'. The constraint is replaced, not
--    edited, because Postgres has no ALTER for a CHECK expression.
--
-- 2. payment_attempts. One row per time a customer is sent to PayU. An order
--    can have several: a failed UPI attempt followed by a successful retry is
--    the normal case, not an error. Each attempt has its own PayU transaction
--    id (txnid), which is how PayU's answer is matched back to an order and
--    how a repeated answer is recognised as a repeat.
--
--    The amount is copied from the order when the attempt starts. PayU's
--    answer is checked against THIS number, never against anything the
--    customer's browser sends.

ALTER TABLE orders DROP CONSTRAINT orders_payment_method_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_method_check
    CHECK (payment_method IN ('upi_manual', 'razorpay', 'cod', 'payu'));

CREATE TABLE payment_attempts (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id      UUID        NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    txnid         TEXT        NOT NULL,
    provider      TEXT        NOT NULL DEFAULT 'payu',
    amount_paise  INTEGER     NOT NULL,
    status        TEXT        NOT NULL DEFAULT 'pending',
    -- PayU's own id for the payment (mihpayid) and the bank's reference
    -- (for UPI, the RRN the customer sees in their app).
    provider_ref  TEXT,
    bank_ref      TEXT,
    mode          TEXT,
    error_message TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT payment_attempts_status_check
        CHECK (status IN ('pending', 'success', 'failure')),
    CONSTRAINT payment_attempts_amount_check CHECK (amount_paise > 0)
);

-- A txnid is what PayU sends back, so it must identify exactly one attempt.
CREATE UNIQUE INDEX payment_attempts_txnid_idx ON payment_attempts (txnid);
CREATE INDEX payment_attempts_order_idx ON payment_attempts (order_id, created_at DESC);

CREATE TRIGGER payment_attempts_set_updated_at
    BEFORE UPDATE ON payment_attempts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
