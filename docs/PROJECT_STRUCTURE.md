# Project structure

```
utsushi/
├── docs/                          # this documentation
├── backend/                       # Go 1.23 + Gin API
│   ├── cmd/
│   │   ├── api/main.go            # wires config → db → repos → services → handlers → server
│   │   ├── migrate/main.go        # up / down / status against ./migrations
│   │   ├── admin/main.go          # create / reset-password. The only way an admin exists
│   │   └── cleanup/main.go        # weekly R2 retention job
│   ├── internal/
│   │   ├── config/                # env loading, validation, typed Config. Fails fast
│   │   ├── db/                    # pgx pool, health check, transaction helper
│   │   ├── models/                # plain structs mirroring tables. No tags beyond db/json
│   │   ├── repository/            # SQL only. One file per aggregate
│   │   │   ├── product_repo.go
│   │   │   ├── category_repo.go
│   │   │   ├── order_repo.go
│   │   │   ├── quote_repo.go
│   │   │   ├── admin_repo.go
│   │   │   └── settings_repo.go
│   │   ├── service/               # business rules. No HTTP, no SQL
│   │   │   ├── product_service.go
│   │   │   ├── order_service.go   # price recomputation, status machine
│   │   │   ├── quote_service.go
│   │   │   ├── auth_service.go    # bcrypt, JWT, token rotation
│   │   │   ├── upload_service.go  # R2 presigning
│   │   │   └── payment_service.go # razorpay, dormant in phase 1
│   │   ├── handler/               # HTTP only. Bind, validate, call service, render
│   │   │   ├── public/
│   │   │   └── admin/
│   │   ├── middleware/            # requestid, logger, recover, cors, ratelimit, auth
│   │   ├── validator/             # shared rules: phone, pincode, slug, money
│   │   ├── response/              # the single envelope + error codes
│   │   └── router/router.go       # every route, in one readable file
│   ├── migrations/                # numbered plain SQL, up and down
│   ├── .env.example
│   └── go.mod
└── frontend/                      # Next.js 15 + TS + Tailwind
    ├── src/
    │   ├── app/
    │   │   ├── (storefront)/      # route group: public shell
    │   │   │   ├── layout.tsx
    │   │   │   ├── page.tsx                 # /
    │   │   │   ├── shop/page.tsx
    │   │   │   ├── c/[category]/page.tsx
    │   │   │   ├── p/[slug]/page.tsx
    │   │   │   ├── cart/page.tsx
    │   │   │   ├── checkout/page.tsx
    │   │   │   ├── order/[orderNumber]/page.tsx
    │   │   │   ├── track/page.tsx
    │   │   │   ├── custom/page.tsx
    │   │   │   ├── studio/page.tsx
    │   │   │   └── policies/[slug]/page.tsx
    │   │   ├── admin/             # route group: admin shell
    │   │   │   ├── layout.tsx     # auth gate + sidebar
    │   │   │   ├── login/page.tsx
    │   │   │   ├── page.tsx       # dashboard
    │   │   │   ├── orders/
    │   │   │   ├── products/
    │   │   │   ├── categories/
    │   │   │   ├── quotes/
    │   │   │   └── settings/
    │   │   ├── api/revalidate/route.ts   # ISR hook called by the Go API
    │   │   ├── sitemap.ts
    │   │   └── robots.ts
    │   ├── components/
    │   │   ├── ui/                # Button, Input, Select, Badge, Skeleton, Dialog
    │   │   ├── storefront/        # ProductCard, SpecLine, SwatchPicker, CartDrawer…
    │   │   ├── admin/             # DataTable, StatusPill, OrderTimeline…
    │   │   └── motion/            # Reveal, Ticker, PrintProgress
    │   ├── lib/
    │   │   ├── api-client.ts      # the ONLY place fetch is called
    │   │   ├── cart.ts            # localStorage reducer
    │   │   ├── money.ts           # paise → ₹, never float
    │   │   ├── whatsapp.ts        # builds the wa.me deep link
    │   │   └── validation.ts      # mirrors backend/internal/validator
    │   ├── types/                 # generated-by-hand DTOs matching API_FLOW.md
    │   └── styles/
    │       ├── globals.css
    │       └── tokens.css         # Layer Lines tokens
    ├── .env.example
    └── tailwind.config.ts
```

---

## Rules that keep it clean

**Backend**

1. A handler never imports `repository`. A repository never imports `gin`.
2. Every exported function on a service takes `ctx context.Context` first.
3. SQL lives only in `repository`. Grepping for `SELECT` outside that folder should return nothing.
4. One file per aggregate. When `order_repo.go` passes ~400 lines, split by read and write, not by random grouping.
5. Errors cross layers as typed sentinels (`service.ErrNotFound`, `ErrConflict`); `handler` maps them to HTTP. Services never return an HTTP status.
6. Anything touching more than one table in a write goes through `db.InTx`.

**Frontend**

1. `fetch` appears in `lib/api-client.ts` and nowhere else.
2. A component in `components/ui` knows nothing about products or orders.
3. Server components by default. `"use client"` is a deliberate choice, justified by state.
4. Money is formatted only by `lib/money.ts`. No ad-hoc `toFixed(2)`.
5. Types in `src/types` match `API_FLOW.md` exactly. If the API changes, both change in the same commit.

**Both**

No file over ~400 lines. No function over ~60. No abstraction introduced for a
single caller.
