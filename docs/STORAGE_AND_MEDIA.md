# Storage and media

Postgres stores no files. Two kinds of binary live in Cloudflare R2: product
images we shoot, and model files customers upload for quotes.

---

## Why R2

| | R2 | S3 | Neon large objects |
| - | -- | -- | ------------------ |
| Egress cost | Free | Charged per GB | n/a |
| Free tier | 10 GB storage | 5 GB, 12 months | Counts against DB storage |
| API | S3-compatible | — | Not suited to files |

Free egress is the deciding factor: product images are the bulk of the bytes
this site will ever serve.

---

## Upload flow — bytes never pass through the API

```mermaid
sequenceDiagram
    participant C as Browser
    participant A as Go API
    participant R as R2

    C->>A: POST /uploads/sign {filename, contentType, sizeBytes, purpose}
    A->>A: validate extension, size cap, purpose; admin token if product_image
    A->>A: key = purpose/yyyy/mm/uuid.ext
    A->>R: presign PUT, 10 min expiry
    A-->>C: {uploadUrl, key, publicUrl?}
    C->>R: PUT the bytes directly
    C->>A: POST /quotes {fileKey} or PATCH /admin/products/:id {media:[{key}]}
    A->>A: verify the key matches one this server signed and exists in R2
```

The Go process never buffers a 50 MB STL. It also means the API container stays
small enough for a free tier.

---

## Buckets and keys

Two buckets. Public access is a per-bucket switch in R2, so the split between
"anyone can read this" and "only the owner can" is a split between buckets, not
between prefixes. (`R2_PRIVATE_BUCKET` is optional; without it customer files
share the public bucket and the API logs a warning at startup.)

| Bucket | Prefix | Contents | Access |
| ------ | ------ | -------- | ------ |
| `R2_BUCKET` | `product/` | Product and category images | Public, via `R2_PUBLIC_BASE_URL` |
| `R2_PRIVATE_BUCKET` | `quote/` | Customer STL / 3MF / STEP files and reference photos | **Private.** Read only via a 15-minute presigned GET from the admin quote screen |

Setup steps are in [R2_SETUP.md](R2_SETUP.md).

## What is built, and where it differs from the first design

- `POST /api/v1/uploads/sign` is public and signs `quote/` keys only.
- `POST /api/v1/admin/uploads/sign` needs the admin cookie and signs `product/` keys only.
  (Two routes instead of one with a `purpose` field: the admin route cannot be
  reached without a login, so there is no purpose a caller can lie about.)
- The server decides the content type from the extension and returns it. A signed
  upload pins the type **and the exact size**, so R2 itself rejects anything else.
- `POST /quotes` accepts only keys the server could have issued
  (`quote/yyyy/mm/<32 hex>.<ext>`). It does not check the object exists in R2.
- Customer photos are stored in `reference_image_urls`, the model in `file_url`.
- `go run ./cmd/r2check` verifies the settings against the real bucket.
- Not built: the weekly cleanup job under Retention below.

Customer model files are somebody's design. They are never public, never used
elsewhere, and never served from a guessable URL. The privacy note on the
custom-print page says so, and this is what makes it true.

---

## Caps and allowed types

| Purpose | Extensions | Max size | Auth to sign |
| ------- | ---------- | -------- | ------------ |
| `product_image` | `.jpg .jpeg .png .webp` | 8 MB | Admin |
| `quote` (model) | `.stl .3mf .step .stp` | 50 MB | None, rate limited |
| `quote` (reference) | `.jpg .jpeg .png .webp` | 8 MB | None, rate limited |

The extension is checked against the declared `contentType` and both must agree.
A signed URL is scoped to the exact key and content type, so a client cannot
reuse it to upload something else.

---

## Image pipeline

Product images are processed once, at upload, by the admin UI before the PUT:
resized to a max 1600px long edge, converted to WebP, quality 82. A 1600px WebP
of a small object on a dark background lands around 90–140 KB.

Served with `Cache-Control: public, max-age=31536000, immutable` — safe because
the key contains a UUID, so a changed image is a new key.

`next/image` is configured with the R2 custom domain in `remotePatterns`, and
renders `srcset` at 400/800/1600.

---

## Retention

| Object | Kept |
| ------ | ---- |
| Product images | Until the product is hard-deleted |
| Quote model files | 180 days from the quote's last status change |
| Quote reference photos | 180 days |

A weekly job in `cmd/cleanup` lists `quote/` objects older than the window whose
`quote_requests` row is `declined` or `expired`, and deletes them. Accepted
quotes that became orders keep their files.
