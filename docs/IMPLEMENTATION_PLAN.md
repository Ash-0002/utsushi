# Implementation plan

Six phases. Each ends with something that runs. Nothing below is started before
the phase above it is finished.

---

## Phase 0 — Foundations

- [x] Architecture documented and reviewed
- [x] Database schema designed
- [x] API surface specified
- [x] Migrations written and parse-checked
- [ ] Neon project created, `DATABASE_URL` in `backend/.env`
- [ ] R2 bucket created, keys in `backend/.env`
- [ ] Repository on GitHub, first commit pushed

## Phase 1 — Backend skeleton

- [ ] `go.mod`, folder structure, `cmd/api` serving `/health`
- [ ] `internal/config` with fail-fast validation
- [ ] `internal/db` pgx pool + `InTx` helper
- [ ] `cmd/migrate` up / down / status
- [ ] Middleware: requestID, recover, logger, CORS, rate limit
- [ ] `internal/response` envelope and error codes
- [ ] **Done when:** `go run ./cmd/migrate up` creates every table and `/health` returns `db: ok`

## Phase 2 — Catalogue, read-only

- [ ] Models, `category_repo`, `product_repo`
- [ ] `ProductService` with filtering, sorting, pagination
- [ ] `GET /categories`, `GET /products`, `GET /products/:slug`
- [ ] Seed script with the real first products
- [ ] **Done when:** the three endpoints return correct JSON against seeded data

## Phase 3 — Admin authentication

- [ ] `cmd/admin create` with bcrypt
- [ ] `AuthService`: login, JWT issue, refresh rotation, reuse detection
- [ ] `RequireAdmin` middleware
- [ ] `/admin/auth/*` endpoints
- [ ] Login lockout and rate limiting
- [ ] **Done when:** login → access a protected route → refresh → logout works, and a reused refresh token revokes the family

## Phase 4 — Orders and the storefront

- [ ] `OrderService`: price recomputation, shipping, status machine, `order_events`
- [ ] `POST /orders`, `GET /orders/:n`, idempotency key
- [ ] Next.js app, Tailwind + Layer Lines tokens, `api-client`, `cart`
- [ ] Home, shop, category, product pages (server-rendered, ISR)
- [ ] Cart, checkout, order-placed, track
- [ ] The four policy pages
- [ ] **Done when:** a real order can be placed end to end and lands in the database

## Phase 5 — Admin panel

- [ ] Admin shell, login page, auth gate, silent refresh
- [ ] Dashboard
- [ ] Order list and detail, status and payment controls
- [ ] Product CRUD with variants and media, ISR revalidation hook
- [ ] Category CRUD, settings
- [ ] **Done when:** a product can be created and an order fulfilled without touching SQL

## Phase 6 — Custom print and media

- [ ] `POST /uploads/sign`, R2 presigning
- [ ] `POST /quotes`, admin quote screens with presigned GET
- [ ] `/custom` page with upload
- [ ] `cmd/cleanup` retention job
- [ ] **Done when:** a customer can upload an STL and the owner can download it from admin

---

## Then, in order of value

1. SEO: product schema, sitemap, per-category copy
2. Motion kit: the six interactions, reduced-motion honoured
3. Razorpay (`PAYMENTS.md` phase 2)
4. Reviews with buyer photos
5. Journal
6. Order tracking timeline for customers

---

## Definition of done, every phase

- Documentation updated in the same commit as the code
- `go vet ./...` and `npm run lint` clean
- Every new endpoint exercised by hand against real data
- No secret, URL or phone number hardcoded
- Error and empty states implemented, not deferred
