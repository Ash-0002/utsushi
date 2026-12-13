# Setting up R2 for uploads

Uploads need two buckets, one token and one CORS rule. About ten minutes.
The site works without any of this: the admin can still paste image URLs, and
customers can still send a quote and share their file on WhatsApp.

## 1. Two buckets

In Cloudflare, **R2 > Create bucket**, twice:

| Bucket | Holds | Public access |
| ------ | ----- | ------------- |
| `utsushi-media` (any name) | Product photos | **On.** Bucket > Settings > Public Development URL > Allow Access |
| `utsushi-private` | Customer STL files and photos | **Off. Never turn it on.** |

Two buckets, not one, because public access is per bucket. With one bucket,
customer files would be readable by anyone who got hold of the link.

## 2. One API token

**R2 > Manage API Tokens > Create API token**:

- Permission: **Object Read & Write**
- Apply to: both buckets (or all buckets)

Copy the Access Key ID and the Secret Access Key. The secret is shown once.

## 3. backend/.env

```
R2_ACCOUNT_ID=          # R2 overview page, or the account id in the dashboard URL
R2_ACCESS_KEY_ID=       # from step 2
R2_SECRET_ACCESS_KEY=   # from step 2
R2_BUCKET=utsushi-media
R2_PRIVATE_BUCKET=utsushi-private
R2_PUBLIC_BASE_URL=https://pub-xxxxxxxx.r2.dev
```

`R2_PUBLIC_BASE_URL` is the Public Development URL from step 1, with no
trailing slash. It is **not** the `*.r2.cloudflarestorage.com` address: that one
is private and a browser cannot show images from it.

In `frontend/.env.local`, set `NEXT_PUBLIC_MEDIA_BASE_URL` to the same value.

## 4. CORS, on both buckets

Browsers upload straight to R2, so each bucket must say your site may. In each
bucket: **Settings > CORS Policy > Add**, paste:

```json
[
  {
    "AllowedOrigins": ["http://localhost:3000", "https://YOUR-SITE.example"],
    "AllowedMethods": ["GET", "PUT", "HEAD"],
    "AllowedHeaders": ["*"],
    "ExposeHeaders": ["ETag"],
    "MaxAgeSeconds": 3600
  }
]
```

Replace `YOUR-SITE.example` with the real address once there is one. Without this
rule every upload fails in the browser with an unhelpful network error.

## 5. Check it

```
cd backend
go run ./cmd/r2check
```

It uploads a few bytes to each bucket, reads them back the way a browser would,
confirms the private bucket is not readable from the public address, and
deletes what it made. Every line should say `OK`. It prints no secrets.

## Where things go

| What | Bucket | Who can read it |
| ---- | ------ | --------------- |
| Product photos | public | Anyone, via `R2_PUBLIC_BASE_URL` |
| Customer models and photos | private | The owner, through a 15-minute signed link on the admin Quotes page |

## Limits

Product photos: .jpg .png .webp, 8 MB, shrunk to 1600px WebP in the browser
before upload. Customer models: .stl .3mf .step .stp, 50 MB. Customer photos:
8 MB, up to four. Signing is limited to 25 a hour per IP.
