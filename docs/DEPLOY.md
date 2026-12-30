# Deploying Utsushi for ₹0

> Hosting on AWS (Amplify and Lambda) instead? Use [DEPLOY_AWS.md](DEPLOY_AWS.md).
> This page is the Render version, which keeps everything in one container.

This puts the whole shop on the internet with no monthly bill: one free
container on Render, a free Neon database, the Cloudflare R2 buckets you already
made, and Resend for the owner's email alerts. It takes about an hour, most of
it waiting for the first build.

You do the clicking in your own accounts. Nothing here asks you to paste a
secret into a chat or a file in the repository.

---

## 1. What you end up with

```
        visitors, phones, the admin panel
                       │  one address: https://utsushi.onrender.com
                       ▼
   ┌──────────────── Render free web service (one container) ───────────────┐
   │  Go server ── /api/v1/*, /health, /livez ──► the API                    │
   │      │                                                                  │
   │      └──── everything else ──► Next.js storefront (loopback only)       │
   └───────────────┬───────────────────────┬──────────────────┬─────────────┘
                   ▼                       ▼                  ▼
             Neon Postgres          Cloudflare R2          Resend
             (all the data)     (product photos, STLs)   (owner's alerts)
```

The site and the API share one address on purpose. The admin login cookie is
`SameSite=Lax`, and a browser will not send it between two different free-tier
domains (`something.vercel.app` and `something.onrender.com` are different
sites). One address means the login works, there is no CORS to configure, and
pages render against the API on the loopback interface in a millisecond.

### Why these hosts

| Need | Chosen | Why not the obvious alternative |
| --- | --- | --- |
| Run the Go API and Next.js | Render free web service | Vercel's free plan is for non-commercial use only, and a shop is commercial. Cloudflare's free Workers cap a Worker at 3 MB, which a Next.js app can exceed. Google Cloud Run is good but needs a billing account with a card. |
| Postgres | Neon free | Render's free Postgres expires after 30 days. |
| Files | Cloudflare R2 | Already set up. |
| Email | Resend free | 100 emails a day, 3,000 a month. |

---

## 2. The one trade-off you must decide on: sleep

A Render free service **goes to sleep after 15 minutes with no visitors**, and
waking it takes about a minute. The first person to arrive after a quiet spell
sees Render's loading page for that minute. Then it is fast until it idles again.

Free instances also get 750 hours a month, about one service running nonstop.

Your options, honestly:

1. **Accept it for launch.** Orders and alerts all work; the first visitor after
   a quiet period waits. Fine while you are getting the first orders.
2. **Ping it every few minutes from a free cron service** so it never sleeps.
   It works, but a Render staff member has said on their community forum that
   keeping a free service awake this way is abuse of the free tier. I have not
   set it up and I would not build a shop's availability on it.
3. **Pay for Starter** (around $7 a month at the time of writing) when orders
   justify it. No sleep. The upgrade is one dropdown and changes nothing else.
4. **Move the same container to another host.** The `Dockerfile` runs anywhere
   that runs Docker and sets `PORT`, including Google Cloud Run, which scales to
   zero and wakes in seconds, at the price of a card on file.

Start with option 1. If a customer ever says "your site did not load", that is
the sign to move to option 3 or 4.

---

## 3. Before you start

**Accounts you need** (all free, make them in this order):

- **Neon** (neon.com). No card.
- **Resend** (resend.com), created with `rashish1313@gmail.com`. The free sender
  `onboarding@resend.dev` can only deliver to the address the Resend account was
  made with. Create an API key with **Sending access** and keep the tab open.
- **Render** (render.com), signed in with GitHub. It may ask for a card to verify
  you; the free plan does not charge it.
- **Cloudflare R2**: you already have it. Have the values from `backend/.env`
  ready to copy: account id, access key id, secret, both bucket names, public URL.

**Push the code.** From the project folder:

```bash
git status --short
```

Read that list. `.env` and `.env.local` must **not** appear, because the
repository is public. They are git-ignored, so they will not, but look. Then
commit and push the way you have been (backend, frontend, docs, and now the
deployment files: `Dockerfile`, `.dockerignore`, `render.yaml`, `docker/`).

On GitHub, open the repository and confirm there is no `.env` file anywhere.

---

## 4. Steps

### Step 1. Neon: make the database

1. New project. Pick the region nearest to Render's **Singapore** region
   (Singapore, if Neon offers it).
2. On the project's dashboard press **Connect**.
3. Turn **Connection pooling OFF**. You want the host that does **not** contain
   `-pooler`. This server keeps its own small pool, and the direct address has no
   pooler quirks.
4. Copy the string. It looks like
   `postgresql://user:password@ep-xxxx.ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require`.
   Leave `channel_binding=require` on the end; the server removes it, because
   this version of the database driver cannot send it.

Keep this string private. It is the key to every order and customer.

### Step 2. Render: create the service

1. **New → Blueprint**, choose your `utsushi` repository. Render reads
   `render.yaml` and lists the service.
2. It asks for each value marked private. Fill them:

   | Value | What to put |
   | --- | --- |
   | `DATABASE_URL` | The Neon string from step 1 |
   | `WHATSAPP_NUMBER`, `NEXT_PUBLIC_WHATSAPP` | Your WhatsApp number, digits only, with country code, e.g. `919876543210` |
   | `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY` | From `backend/.env` |
   | `R2_BUCKET`, `R2_PRIVATE_BUCKET` | The public and the private bucket names |
   | `R2_PUBLIC_BASE_URL`, `NEXT_PUBLIC_MEDIA_BASE_URL` | The public bucket's `https://pub-….r2.dev` address, the same in both |
   | `RESEND_API_KEY` | The Resend key |
   | `ORDER_ALERT_TO` | `rashish1313@gmail.com` |
   | `NEXT_PUBLIC_SITE_URL` | Your best guess, `https://utsushi.onrender.com`. You fix it in step 4 |
   | `ADMIN_BASE_URL` | The same plus `/admin`: `https://utsushi.onrender.com/admin`. Fix it in step 4 |

   `JWT_SECRET` and `FRONTEND_REVALIDATE_SECRET` are generated by Render. You
   never see or type them.

3. **Apply.** The first build takes roughly 8 to 15 minutes: it compiles the Go
   server and builds the storefront. Watch the **Logs** tab.

When it is live you will see these lines in the log, in order:

```
applied  0001_extensions … applied  0010_promos_and_instagram
▲ Next.js 15 … Ready
warmup: storefront cache cleared
serving the storefront through this process
trusting forwarded client addresses   proxy_hops=1
listening   addr=:10000
```

The migrations create every table on first boot and do nothing on later boots.

### Step 3. Look at the address Render gave you

Open the service. Its address is at the top, such as
`https://utsushi-x7k2.onrender.com`. If Render added letters because `utsushi`
was taken, that is the real address, and step 4 matters.

Check `https://YOUR-ADDRESS/livez`. You should see `{"data":{"status":"ok"}}`.
Then open the address itself: the shop should appear (empty, with no products
yet).

### Step 4. Tell the app its real address

In Render, open the service → **Environment** and set:

| Variable | Value |
| --- | --- |
| `NEXT_PUBLIC_SITE_URL` | `https://YOUR-ADDRESS` (no trailing slash) |
| `ADMIN_BASE_URL` | `https://YOUR-ADDRESS/admin` |

`NEXT_PUBLIC_SITE_URL` is baked into the pages at build time, so saving it
triggers a rebuild. Wait for it. `ADMIN_BASE_URL` is what the email alert links
to.

### Step 5. Allow uploads from the new address (R2)

Photo and STL uploads go from the browser straight to R2, so each bucket must
allow your site's address. In Cloudflare → R2 → each bucket → **Settings →
CORS Policy**, set (replace the address):

```json
[
  {
    "AllowedOrigins": ["https://YOUR-ADDRESS"],
    "AllowedMethods": ["GET", "PUT", "HEAD"],
    "AllowedHeaders": ["*"],
    "ExposeHeaders": ["ETag"],
    "MaxAgeSeconds": 3600
  }
]
```

Keep `http://localhost:3000` in the list as a second origin if you still develop
locally. Do both buckets.

### Step 6. Create the admin login

The admin account is made from your own computer, against the production
database. The database address is a secret, so type it without it landing in your
shell history:

```bash
cd backend
read -s DATABASE_URL; export DATABASE_URL     # paste the Neon string, press Enter
export JWT_SECRET=anything-at-least-32-characters-long-for-this-one-command
go run ./cmd/admin create -email you@example.com -name "Your Name"
unset DATABASE_URL JWT_SECRET
```

It asks for a password. Use a long one you have not used anywhere else. Do the
same for Ashish with his own email.

Do **not** run `go run ./cmd/seed` against this database. It loads demo products
and is only for development.

### Step 7. Sign in and make it real

Open `https://YOUR-ADDRESS/admin`, sign in, then:

1. **Settings**: your UPI id, shipping rate and free-shipping threshold,
   WhatsApp number.
2. **Products**: add the real ones with real photos.
3. **Instagram**: add the real reel or post links.
4. **Promo codes**: any you want live at launch.

---

## 5. Check it works (do all of these)

- [ ] `/livez` answers, and `/health` says `"db":"ok"`.
- [ ] The home page shows your products, not the empty message.
- [ ] Place a test order from your phone on mobile data. The confirmation shows
      an order number and a UPI QR.
- [ ] **Your email**: `rashish1313@gmail.com` gets "New order UTS-…" within a
      minute. If not, Render → Logs → search `order alert`. The line says why
      (`provider_status=403` usually means the Resend account was created with a
      different email than `ORDER_ALERT_TO`).
- [ ] Send a custom quote from `/custom`. A "New quote request Q-…" email
      arrives.
- [ ] Sign in to the admin, see the test order, and **cancel** it.
- [ ] Upload a product photo in the admin. If it says it could not reach the
      file store, the R2 CORS rule (step 5) does not match the address.
- [ ] **Visitor addresses are right.** Open a search engine on your phone, on
      mobile data (not wifi), and look up "what is my IP". Then sign in to the
      admin from that phone with a wrong password once. In Render → Logs find
      `admin login refused` and read its `ip=`. **It must be the address you just
      looked up.** If it is something else (a `10.x` address, a Render or
      Cloudflare address, or the same address no matter who tries), raise
      `TRUSTED_PROXY_HOPS` by one, redeploy, and try again. Stop at the first
      value that shows your own address. Too low lumps every visitor into one
      rate-limit bucket; too high would let a visitor pick the address the
      limits see, so never go past the first value that matches.

---

## 6. What to watch, and the limits you can hit

| Thing | Limit | If you pass it |
| --- | --- | --- |
| Render free | Sleeps after 15 min idle, about 1 min to wake. 750 hours a month | See section 2 |
| Neon free | 100 compute-hours and 1 GB of storage per project, per month. Sleeps after 5 minutes without a query | Compute stops until the next month. Data is kept. Upgrade or wait |
| Resend free | 100 emails a day, 3,000 a month | The send fails (visible in the logs), the order still succeeds |
| R2 | Free allowance is generous; the `r2.dev` address is for non-production use and is rate limited by Cloudflare | Fine at launch volume. A custom domain on the bucket is the production path |
| Render free memory | 512 MB shared by the Go server and Next.js | The process restarts. If you see it often, move to Starter |

The database only wakes when a real page or order needs it. `/livez`, which
Render's health check calls, never touches it, so it does not use up Neon's
hours.

Where to look: Render → **Logs** for the server, Neon → **Monitoring** for
compute hours, Resend → **Emails** for sends.

---

## 7. Updating the site later

Commit and push to `main`. Render rebuilds and swaps the new version in. New
migrations run on their own as it starts.

**Rolling back:** Render → **Events** → pick the previous deploy → **Rollback**.
That restores the code. It does not undo a database migration; the `down` files
exist for development only. Write migrations so the previous version of the code
still works against them (add columns, do not rename or drop them in the same
release).

**A forgotten admin password:** run the step 6 command again with
`reset-password` in place of `create`.

---

## 8. Before you tell anyone the address

- [ ] Replace `[BUSINESS NAME]`, `[ADDRESS]`, `[EMAIL]` and `[GSTIN]` in the four
      policy pages (`frontend/src/app/(storefront)/policies/`). They are public
      and currently show the placeholders.
- [ ] Replace the demo catalogue and demo Instagram posts with real ones.
- [ ] Confirm the UPI id in Settings is the one you will check payments on.
      **Confirm payments from your bank app only, never from a customer's
      screenshot.**
- [ ] Check the site on a real phone, on mobile data.

---

## 9. Environment reference

Set in Render → Environment. Nothing in this table belongs in the repository.

| Variable | Needed | What it is |
| --- | --- | --- |
| `APP_ENV` | yes (set by the blueprint) | `production` turns on Secure cookies and HSTS |
| `DATABASE_URL` | yes | Neon direct connection string |
| `JWT_SECRET` | yes (generated) | Signs admin sessions. 32+ characters |
| `WHATSAPP_NUMBER` | yes | Digits with country code. The server refuses to start in production without it |
| `TRUSTED_PROXY_HOPS` | yes (starts at `1`) | Proxies between the internet and the server. Confirm it with the check in section 5 |
| `RUN_MIGRATIONS` | set to `true` | Apply new migrations on every start |
| `FRONTEND_REVALIDATE_SECRET` | yes (generated) | Lets the container clear the page cache as it starts |
| `R2_*`, `R2_PUBLIC_BASE_URL` | for uploads | Without them uploads answer 503 and the rest still works |
| `NEXT_PUBLIC_MEDIA_BASE_URL` | with R2 | Same as `R2_PUBLIC_BASE_URL`. Lets the image optimiser load only from your bucket |
| `NEXT_PUBLIC_SITE_URL` | yes | The site's own address. Build time |
| `NEXT_PUBLIC_WHATSAPP`, `NEXT_PUBLIC_INSTAGRAM` | optional | Shown on the site. Build time |
| `RESEND_API_KEY`, `ORDER_ALERT_TO`, `ORDER_ALERT_FROM`, `ADMIN_BASE_URL` | for alerts | Leave `RESEND_API_KEY` empty to switch alerts off. If it is set, the other three must be valid or the server refuses to start |
| `PAYU_KEY`, `PAYU_SALT`, `PUBLIC_SITE_URL` | for online payment | Leave `PAYU_KEY` and `PAYU_SALT` empty to switch PayU off. If one is set the other must be too. `PUBLIC_SITE_URL` is the site's https address and is required once PayU is on. See `PAYMENTS.md` |
| `PAYU_MODE`, `PAYU_METHODS` | no | `test` (default) or `live`; `upi` (default) or `all`. Live also needs PayU's business approval |
| `CORS_ORIGINS` | no | Not needed: the site and API share an address |

Values marked "build time" are written into the pages when the image is built.
Changing one in Render triggers a rebuild.

---

## 10. Known limits of this setup

- **Cold start.** Section 2.
- **Page cache is lost on every restart.** It lives on the container's disk.
  The container clears and refills it at start, so it costs a slower first visit
  to each page, never wrong data.
- **One instance only.** The rate limiters and login lockout count in memory, so
  two instances would each count separately. Do not scale out without moving
  those to the database first.
- **Admin edits show on the storefront within five minutes**, not instantly.
  The cache-clearing route exists (`POST /api/revalidate`); wiring the admin
  saves to call it is a small follow-up.
- **No Content-Security-Policy on the pages yet.** The API sends a strict one;
  Next.js needs per-request nonces for its inline scripts, which is its own task.
