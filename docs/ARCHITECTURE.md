# Architecture

## 1. What we are building

A made-to-order 3D printing shop with three audiences:

| Audience       | Surface              | Auth           |
| -------------- | -------------------- | -------------- |
| Buyers         | Storefront `/`       | None, ever     |
| Pooja & Ashish | Admin panel `/admin` | Email + password |
| Nobody yet     | —                    | —              |

The hard constraint that shaped every decision below: **it must cost nothing to
run at launch**, and there will be fewer than ten products and a handful of
orders a week for the first few months.

---

## 2. System shape

```mermaid
flowchart LR
    subgraph Browser
        SF["Storefront<br/>Next.js RSC + client cart"]
        AD["Admin panel<br/>Next.js client"]
    end

    subgraph Edge["Vercel / Cloudflare Pages"]
        NX["Next.js server<br/>SSR + ISR"]
    end

    subgraph API["Go + Gin  :8080"]
        RT["Router + middleware"]
        SVC["Services"]
        REPO["Repositories"]
    end

    DB[("PostgreSQL<br/>Neon")]
    R2[("Object storage<br/>Cloudflare R2")]
    WA["WhatsApp<br/>deep link"]
    RZP["Razorpay<br/>phase 2"]

    SF --> NX
    AD --> NX
    NX -->|"REST /api/v1"| RT
    RT --> SVC --> REPO --> DB
    SVC --> R2
    SF -.->|"order handoff"| WA
    SVC -.->|"phase 2"| RZP
```

### Request path

```mermaid
sequenceDiagram
    participant B as Browser
    participant N as Next.js
    participant G as Gin router
    participant M as Middleware
    participant H as Handler
    participant S as Service
    participant R as Repository
    participant D as Postgres

    B->>N: GET /p/desk-pen-cup
    N->>G: GET /api/v1/products/desk-pen-cup
    G->>M: requestID, logger, recover, CORS, rateLimit
    M->>H: ProductHandler.GetBySlug
    H->>H: bind + validate params
    H->>S: ProductService.GetBySlug(ctx, slug)
    S->>R: ProductRepo.FindBySlug(ctx, slug)
    R->>D: SELECT ... WHERE slug = $1 AND deleted_at IS NULL
    D-->>R: row
    R-->>S: *models.Product
    S-->>H: DTO
    H-->>N: 200 {"data": {...}}
    N-->>B: rendered HTML
```

---

## 3. Technology stack, and the reasoning

### Backend — Go 1.23 + Gin

Chosen deliberately over keeping the API inside Next.js route handlers.

**Honest trade-off, recorded here so it is not relitigated:** Next.js route
handlers would have been free to host and one deploy instead of two. A separate
Go service needs its own host — on a free tier that means multi-second cold
starts on the first request of the day, and otherwise roughly ₹500/month. We
accepted that cost because Go/Gin is the team's primary backend stack, the
service is the kind of work the team wants on its public record, and a clean
separation between storefront rendering and business logic is easier to reason
about as the order flow grows.

Within Go: Gin for routing and middleware, `pgx/v5` as the Postgres driver
(connection pooling, prepared statements, no ORM), `golang-migrate` style plain
SQL migrations run by our own small `cmd/migrate`. No ORM — the queries here are
simple and an ORM would add a layer without removing one.

### Frontend — Next.js 15, TypeScript, Tailwind

- **Server components** for the storefront, so product pages are HTML on first
  paint. This matters more than anything else: traffic arrives from an Instagram
  reel on a mid-range Android phone.
- **ISR** on category and product pages, revalidated on admin write.
- **Client components** only where there is state: cart, filters, checkout form,
  the whole admin panel.
- **Tailwind** with the Layer Lines tokens, no component library. The design is
  specific enough that a library would be fought rather than used.

### Database — PostgreSQL on Neon

Free tier is generous enough for years at this volume. Scale-to-zero suits a shop
that gets a handful of orders a day. Money is stored as **integer paise**, never
float. Soft deletes on `products` only; everything else is hard-deleted or never
deleted.

### Storage — Cloudflare R2

Neon stores no files. Product images and customer-uploaded STL files go to R2
(S3-compatible, free egress). The API issues presigned PUT URLs; bytes never pass
through the Go process. See `STORAGE_AND_MEDIA.md`.

---

## 4. Module map

```mermaid
flowchart TD
    subgraph Public
        CAT["Catalogue<br/>categories, products, variants, media"]
        ORD["Orders<br/>create, track"]
        QT["Quotes<br/>custom print requests"]
        PAY["Payments<br/>phase 2"]
    end
    subgraph Admin
        AUTH["Auth<br/>login, refresh, logout"]
        DASH["Dashboard"]
        PMAN["Product management"]
        OMAN["Order management"]
        QMAN["Quote management"]
        MED["Media"]
        SET["Settings"]
    end
    AUTH --> DASH & PMAN & OMAN & QMAN & MED & SET
    PMAN --> CAT
    OMAN --> ORD
    QMAN --> QT
    MED --> CAT
```

Each module owns one repository, one service and one handler. A handler never
touches a repository directly; a repository never knows about HTTP.

---

## 5. The cart is not on the server

The cart lives in `localStorage` in the browser. There is no cart table, no cart
API and no cart session.

Why: a server cart needs identity, and we decided buyers have no accounts. A
guest cart keyed by cookie would be a table, a cleanup job and a merge rule, to
solve a problem that `localStorage` solves in forty lines. Prices and stock are
re-validated server-side at order creation, which is the only moment correctness
actually matters.

---

## 6. Order lifecycle

```mermaid
stateDiagram-v2
    [*] --> received: POST /orders
    received --> queued: admin accepts, payment confirmed
    received --> cancelled: no payment / customer cancels
    queued --> printing: goes on the plate
    printing --> packed: comes off, inspected
    printing --> queued: print failed, reprint
    packed --> shipped: courier picks up
    shipped --> delivered
    shipped --> cancelled: lost, refunded
    delivered --> [*]
    cancelled --> [*]
```

Payment status is tracked separately (`pending`, `paid`, `refunded`, `failed`)
because in phase 1 an order can sit at `received`/`pending` for a day while the
UPI transfer is confirmed by hand. Every transition writes a row to
`order_events` — that is the audit log, and it is the only one we build.

---

## 7. What is deliberately out of scope

Recorded so nobody adds them by reflex:

| Not building              | Why |
| ------------------------- | --- |
| Buyer accounts, login, password reset | Seven products. An account gate costs orders and gains nothing |
| Roles and permissions system | Two users, both owners. A `role` column suffices |
| Admin activity log table | `order_events` covers the only history that matters |
| Server-side cart | See section 5 |
| Wishlist, loyalty, coupons | No evidence anyone wants them yet |
| Review moderation workflow | Reviews are inserted by admin from WhatsApp replies |
| Multi-currency, multi-warehouse | One country, one flat |
| GraphQL | REST with eight resources |
| Microservices, message queues | One service, one database |

Anything on this list goes back on the table only with a concrete reason from
real orders.

---

## 8. Deployment

```mermaid
flowchart LR
    GH["GitHub<br/>main"] -->|push| RND
    subgraph RND["Render (free): one container, one public address"]
      GO["Go API<br/>public front door"] -->|"everything that is not /api/v1"| NX["Next.js<br/>loopback only"]
    end
    RND --> NEON[("Neon Postgres")]
    RND --> R2[("Cloudflare R2")]
    RND --> RS["Resend<br/>owner alerts"]
```

One image runs both servers. The Go server owns the public port and the
storefront sits behind it, so the browser sees a single address. That is a
requirement, not a convenience: the admin cookie is `SameSite=Lax`, which a
browser will not send between two different free-tier domains. Pages are
rendered against the API on the loopback interface, and migrations run at
container start. `docs/DEPLOY.md` has the steps, the limits of each free tier,
and what to upgrade first.

## 9. Non-functional targets

| Concern        | Target                                                     |
| -------------- | ---------------------------------------------------------- |
| Product page   | Largest Contentful Paint under 2.5s on a mid-range Android, 4G |
| API            | p95 under 200ms excluding cold start                        |
| Images         | WebP, max 1600px, lazy below the fold                       |
| Accessibility  | Keyboard reachable, 4.5:1 contrast, real form labels        |
| Reduced motion | Every animation disabled under `prefers-reduced-motion`     |
