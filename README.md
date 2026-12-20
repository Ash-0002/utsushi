# Utsushi

Made-to-order 3D printed objects. Storefront, admin panel and API.

Utsushi (写し, "a copy") prints small everyday objects to order in Noida. Nothing
is held in stock: a customer orders, the object goes on the printer that week,
and it ships. The product pages carry the material, layer height, weight and
print time for every object, which is the thing that distinguishes the shop from
a reseller.

---

## What this repository contains

| Path        | What it is                                                      |
| ----------- | --------------------------------------------------------------- |
| `docs/`     | Architecture, schema, API and flow documentation. Read this first |
| `backend/`  | Go 1.23 + Gin API, PostgreSQL (Neon)                              |
| `frontend/` | Next.js 15 + TypeScript + Tailwind, storefront and admin panel    |
| `Dockerfile`, `render.yaml`, `docker/` | The free-tier deployment. Start at `docs/DEPLOY.md` |

---

## Scope, in one paragraph

Buyers do **not** have accounts. Checkout is guest-only: name, WhatsApp number
and address. At launch the checkout hands the order to WhatsApp and payment is
settled over UPI by hand; a Razorpay flow is wired in later behind the same
screen. The only people who log in are the two owners, through `/admin`. There
is no role or permission system beyond a single `role` column, and no customer
support ticketing, wishlist, loyalty or review moderation. See
`docs/ARCHITECTURE.md` for why each of those is out.

---

## Prerequisites

- Go 1.23 or newer
- Node.js 20 or newer
- A PostgreSQL database — a free Neon project is enough
- An S3-compatible bucket for images and customer uploads (Cloudflare R2 free tier)

---

## Setup

```bash
git clone <this repo>
cd utsushi
```

### 1. Database

Create a Neon project, then copy the pooled connection string.

```bash
cd backend
cp .env.example .env
# edit .env and set DATABASE_URL
```

### 2. Backend

```bash
cd backend
go mod download
go run ./cmd/migrate up      # applies docs-matching schema from ./migrations
go run ./cmd/api             # listens on :8080
```

Create the first admin user (there is no public registration):

```bash
go run ./cmd/admin create --email you@example.com --name "Your Name"
```

It prompts for a password, hashes it with bcrypt and inserts one row into
`admin_users`. This is the only way an admin account is ever created.

### 3. Frontend

```bash
cd frontend
cp .env.example .env.local
# set NEXT_PUBLIC_API_URL=http://localhost:8080
npm install
npm run dev                  # http://localhost:3000
```

Storefront is at `/`. Admin panel is at `/admin`.

---

## Environment variables

Every variable is documented in `backend/.env.example` and
`frontend/.env.example`. Nothing is ever hardcoded, and `.env` files are
gitignored. The short version:

**Backend**

| Variable              | Purpose                                            |
| --------------------- | -------------------------------------------------- |
| `DATABASE_URL`        | Neon pooled connection string                       |
| `PORT`                | API port, default 8080                              |
| `APP_ENV`             | `development` or `production`                       |
| `JWT_SECRET`          | Signs admin access tokens. 32+ random bytes         |
| `CORS_ORIGINS`        | Comma-separated frontend origins                    |
| `R2_*`                | S3-compatible storage for media and STL uploads     |
| `RAZORPAY_*`          | Empty until payments go live                        |
| `WHATSAPP_NUMBER`     | The number checkout hands orders to                 |

**Frontend**

| Variable              | Purpose                                            |
| --------------------- | -------------------------------------------------- |
| `NEXT_PUBLIC_API_URL` | Base URL of the Go API                              |
| `NEXT_PUBLIC_WHATSAPP`| Shop WhatsApp number, used to build the order link  |

---

## Documentation

Read in this order:

1. [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — system shape, and what was deliberately left out
2. [`docs/DATABASE.md`](docs/DATABASE.md) — tables, relationships, indexes, migrations
3. [`docs/API_FLOW.md`](docs/API_FLOW.md) — every endpoint, with request and response bodies
4. [`docs/FRONTEND_FLOW.md`](docs/FRONTEND_FLOW.md) — storefront and admin journeys
5. [`docs/SECURITY.md`](docs/SECURITY.md) — admin auth, validation, rate limiting
6. [`docs/PAYMENTS.md`](docs/PAYMENTS.md) — the WhatsApp phase and the Razorpay phase
7. [`docs/STORAGE_AND_MEDIA.md`](docs/STORAGE_AND_MEDIA.md) — images and customer STL uploads
8. [`docs/PROJECT_STRUCTURE.md`](docs/PROJECT_STRUCTURE.md) — every folder and what belongs in it
9. [`docs/IMPLEMENTATION_PLAN.md`](docs/IMPLEMENTATION_PLAN.md) — phased checklist
10. [`docs/DESIGN_SYSTEM.md`](docs/DESIGN_SYSTEM.md) — Layer Lines tokens, components, motion

Documentation is kept in step with the code. A change to a route, a table or a
flow updates its document in the same commit.

---

## Design

The interface follows the **Layer Lines** direction: near-black ground, bone
text, one acid-lime accent, JetBrains Mono for every number and label, Inter for
prose. Product cards carry a spec line (`PLA+ / 0.24 / 66 G`). Tokens live in
`frontend/src/styles/tokens.css` and are mirrored into the Tailwind theme.

---

## Licence

Private. All rights reserved.
