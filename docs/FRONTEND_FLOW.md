# Frontend flow

Next.js 15 App Router. Two shells in one app: a public storefront with no
navigation chrome beyond a header, and an admin panel behind a login.

---

## Route map

```mermaid
flowchart TD
    subgraph Storefront["Storefront — public, no login"]
        H["/"] --> S["/shop"]
        H --> C["/c/[category]"]
        H --> CU["/custom"]
        S --> P["/p/[slug]"]
        C --> P
        P --> CART["/cart"]
        CART --> CO["/checkout"]
        CO --> OK["/order/[orderNumber]"]
        H --> TR["/track"]
        H --> ST["/studio"]
        H --> POL["/policies/*"]
    end

    subgraph Admin["Admin — login required"]
        L["/admin/login"] --> D["/admin"]
        D --> AO["/admin/orders"] --> AOD["/admin/orders/[id]"]
        D --> AP["/admin/products"] --> APD["/admin/products/[id]"]
        AP --> APN["/admin/products/new"]
        D --> AC["/admin/categories"]
        D --> AQ["/admin/quotes"] --> AQD["/admin/quotes/[id]"]
        D --> AS["/admin/settings"]
    end
```

| Route | Rendering | Data |
| ----- | --------- | ---- |
| `/` | Server, ISR 300s | `GET /categories`, `GET /products?sort=newest&limit=4` |
| `/shop` | Server shell + client filters | `GET /products` |
| `/c/[category]` | Server, ISR 300s, `generateStaticParams` | `GET /products?category=` |
| `/p/[slug]` | Server, ISR 300s, `generateStaticParams` | `GET /products/:slug` |
| `/cart` | Client | localStorage only |
| `/checkout` | Client | `POST /orders` |
| `/order/[orderNumber]` | Client | from the create response |
| `/track` | Client | `GET /orders/:n?phone=` |
| `/custom` | Client form | `POST /uploads/sign`, `POST /quotes` |
| `/admin/**` | Client | admin API, cookie auth |

Storefront pages are server-rendered because the audience arrives from an
Instagram reel on a mid-range Android phone. Everything with state is a client
island inside a server page, never the other way round.

---

## The cart

```mermaid
flowchart LR
    A["Add to cart"] --> B["CartProvider<br/>React context"]
    B --> C["localStorage<br/>uts_cart_v1"]
    B --> D["Header count"]
    B --> E["/cart"]
    E --> F["/checkout"]
    F -->|"POST /orders"| G["Server recomputes<br/>every price"]
```

Stored shape — ids and quantities only, never prices:

```ts
type CartLine = { productId: string; variantId: string; quantity: number };
type Cart = { v: 1; lines: CartLine[]; updatedAt: number };
```

Display prices are re-fetched on mount so a stale cart from last week cannot
show last week's price. The authoritative total comes back from `POST /orders`.
A cart older than 30 days is discarded on read.

---

## Checkout, phase 1

```mermaid
sequenceDiagram
    participant U as Customer
    participant F as Checkout page
    participant A as API
    participant W as WhatsApp

    U->>F: fills name, phone, address
    F->>F: client validation (same rules as server)
    U->>F: taps "Send order on WhatsApp"
    F->>A: POST /orders {channel:"whatsapp"}
    A-->>F: 201 {orderNumber, totalPaise, whatsappUrl}
    F->>F: clear cart, route to /order/UTS-00041
    F->>W: window.location = whatsappUrl
    Note over U,W: WhatsApp opens pre-filled with items, address, total
```

The order row exists **before** WhatsApp opens. If the customer never sends the
message, the order sits at `received`/`pending` and shows in the admin queue as
abandoned — which is information worth having.

---

## States every list and detail screen must implement

| State | Treatment |
| ----- | --------- |
| Loading | Skeleton in the shape of the content. Never a spinner, never a layout shift |
| Empty | A sentence and one action. `/shop` with filters applied offers "clear filters" |
| Error | What failed, a retry button, and the WhatsApp link |
| Offline | Toast; the cart still works because it is local |
| Partial | Product page renders with no reviews, no related items, no second image |

---

## Responsive rules

| Breakpoint | Storefront | Admin |
| ---------- | ---------- | ----- |
| `< 640px` | 2-up product grid, filters in a bottom sheet, sticky add-to-cart bar | Sidebar collapses to a drawer; tables become stacked cards |
| `640–1024px` | 3-up grid, filter rail above the grid | Sidebar as icons |
| `> 1024px` | 4-up grid, filter rail on the left | Sidebar expanded |

Tap targets are 44px minimum everywhere, which is why the colour swatches are
40px with 10px gaps rather than the 26px they look like in the mockups.

---

## Admin shell

`/admin/layout.tsx` calls `GET /admin/auth/me` once. Unauthenticated → redirect
to `/admin/login?next=`. The sidebar carries: Dashboard, Orders (with a count
badge for `received`), Products, Categories, Quotes (badge for `new`), Settings.

Access-token expiry is invisible: a single API client wrapper catches `401`,
calls `POST /admin/auth/refresh` once, replays the original request, and only
redirects to login if the refresh also fails.
