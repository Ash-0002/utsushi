# Security

Threat model for a two-person shop: opportunistic credential stuffing against
`/admin/login`, scripted abuse of the public write endpoints, and accidental
exposure of customer addresses. Not nation-state actors.

---

## Admin authentication

Login is the only authentication surface. There is no public registration, no
password reset by email, and no OAuth. A lost password is fixed by running
`cmd/admin reset-password` on a machine with the database URL.

| Decision | Choice | Why |
| -------- | ------ | --- |
| Password hashing | bcrypt, cost 12 | Tunable, well understood, in the standard ecosystem |
| Access token | JWT, HS256, 15 minutes | Short enough that revocation lag does not matter |
| Refresh token | Opaque 32 random bytes, 30 days, SHA-256 at rest | A database leak exposes no usable session |
| Transport | `httpOnly`, `Secure`, `SameSite=Lax` cookies | Not readable by JavaScript, so XSS cannot lift the session |
| Rotation | Every refresh issues new, revokes old | Limits the window of a stolen token |
| Reuse detection | A revoked token revokes the whole family | Turns token theft into an immediate logout |

`SameSite=Lax` rather than `Strict` because the admin is reached from bookmarks
and links. The admin API is same-site with the frontend in production.

### Login hardening

- Identical response and timing for unknown email and wrong password. On an
  unknown email the handler still runs bcrypt against a dummy hash.
- 5 attempts per IP per 15 minutes, then `429` with `Retry-After`.
- 10 failed attempts for one account within an hour locks it for an hour.
- `is_active = false` returns `403`, never a hint that the password was right.

---

## Authorisation

One role, `owner`. `RequireAdmin` middleware validates the JWT signature and
expiry, loads the user, and rejects inactive accounts. Every `/admin/*` route
sits behind it. There is no per-resource ownership check because every admin can
see everything by design.

When a second role is ever added, it goes in the middleware as a declarative
list per route group — not as scattered `if` statements in handlers.

---

## Input validation

Validation happens twice and the rules are written once, in
`internal/validator`. Handlers bind into a request struct with `binding` tags;
anything beyond shape (a pincode regex, a phone normaliser, a price range) is a
named validator function the frontend mirrors.

Never trusted from the client: prices, totals, shipping, order status, product
availability, `created_at`, any id that implies ownership. `POST /orders` sends
product ids and quantities; everything monetary is recomputed server-side.

---

## SQL

`pgx` with parameterised queries only. No string concatenation into SQL
anywhere, including the admin search — `q` is passed as a parameter to
`ILIKE '%' || $1 || '%'`. No ORM, so there is no query builder that can be
tricked into interpolating.

---

## Rate limits

| Endpoint | Limit | Key |
| -------- | ----- | --- |
| `POST /orders` | 5 / 10 min | IP |
| `POST /quotes` | 3 / hour | IP |
| `POST /uploads/sign` | 10 / hour | IP |
| `GET /orders/:n` | 20 / hour | IP |
| `POST /admin/auth/login` | 5 / 15 min | IP |
| Everything else public | 120 / min | IP |
| Admin, authenticated | 600 / min | account |

In-memory token bucket. At this traffic a shared store is not justified; when
the API runs on more than one instance this moves to Postgres or Redis, and that
is the trigger to revisit it.

---

## Customer data

| Rule | Detail |
| ---- | ------ |
| Collected | Name, phone, address, optional email. Nothing else |
| Not collected | Date of birth, gender, any government id, any payment instrument |
| Public tracking | Returns status and item names only. Never address, never email |
| Card data | Never touches our servers. Razorpay's checkout handles it |
| Logs | Phone numbers masked to last 4; addresses never logged |
| Retention | Orders kept indefinitely for GST. Quote files deleted from R2 after 180 days |

---

## Secrets

Everything via environment. `.env` is gitignored, `.env.example` is committed
with empty values. No secret is ever a default in code — the config loader
**fails to start** if `JWT_SECRET` or `DATABASE_URL` is missing, rather than
falling back to something insecure.

---

## HTTP headers

Set on every response by middleware:

```
Strict-Transport-Security: max-age=31536000; includeSubDomains
X-Content-Type-Options: nosniff
X-Frame-Options: DENY
Referrer-Policy: strict-origin-when-cross-origin
Content-Security-Policy: default-src 'self'; img-src 'self' https://<r2-host> data:; ...
```

CORS allows exactly the origins in `CORS_ORIGINS`, with credentials. No `*`.

---

## What we are not doing yet, and the trigger for each

| Not yet | Add when |
| ------- | -------- |
| 2FA on admin | A third person gets access |
| WAF | Scripted abuse actually appears in the logs |
| Audit log beyond `order_events` | Someone other than the two owners can write |
| Secret rotation automation | More than two environments exist |
