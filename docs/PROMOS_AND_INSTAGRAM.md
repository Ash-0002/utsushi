# Promo codes and the Instagram strip

Both are managed in the admin panel (Promo codes, Instagram). Migration
`0010_promos_and_instagram` creates the tables.

## Promo codes

- A code is **percent off** (optionally capped) or **rupees off**, judged on
  the items total before shipping. Shipping is never discounted.
- Free shipping is judged **after** the discount: a Rs 1,000 basket with a
  Rs 200 code is Rs 800 and pays shipping.
- Optional limits: minimum order, start and end date (end of that day, India
  time), total uses, one use per phone number.
- The server prices every order again from the catalogue and re-checks the
  code. The checkout "Apply" button (`POST /api/v1/promo/preview`) is display
  only, and is rate limited (15 per 10 minutes per IP) because it can be used
  to guess codes.
- The use is taken inside the same transaction as the order. Two customers
  racing for the last use: exactly one wins. Cancelling an order gives its use
  back; the order keeps its `promo_code` and `discount_paise` as history.
- The database enforces `total = subtotal - discount + shipping` and
  `used_count <= max_uses`.
- A used code cannot be deleted, only switched off. What a code is worth
  (percent/amount) is set at creation; make a new code to change the deal.

## Instagram strip

- Each post is a cover image plus the link to the reel or post. Links must be
  `https://` on instagram.com / www.instagram.com / instagr.am.
- Upload a cover (stored under `social/` in the public bucket) or paste an
  https address or a `/reels/...` path under `frontend/public`.
- Up to 12 posts; smallest position first; untick "Show on the home page" to
  hide without deleting.
- The home page is cached for up to about 5 minutes, so a change is not
  instant.
- `go run ./cmd/seed` (development only) adds 5 sample posts, and only into an
  empty strip.
