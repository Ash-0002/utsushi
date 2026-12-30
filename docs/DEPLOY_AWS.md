# Deploying Utsushi on AWS

The site runs on Amplify and the Go API runs on Lambda. Allow about an hour.
You type every key into AWS yourself. Nothing secret goes in the repository.

```
 visitor ──► Amplify (Next.js) ── /api/v1/* ──► Lambda (the Go API) ──► Neon
             the only address            passed on         │
             a browser ever sees                          ├──► Cloudflare R2
                                                          └──► Resend
```

The browser never talks to Lambda directly. Amplify passes API calls on, which
is what keeps the admin login working: its cookie only travels to the site's own
address.

## Before you start

- [ ] The latest code is pushed to GitHub.
- [ ] A Neon database exists. Copy its connection string **without** `-pooler`.
- [ ] R2 keys (`docs/R2_SETUP.md`) and a Resend key. Both can be added later.
- [ ] Ashish is around for two minutes. The repository is on his account, so he
      may have to approve Amplify.

## 1. Set a spending alert

AWS console → **Billing and Cost Management → Budgets → Create budget → Zero
spend budget**. It emails you as soon as anything costs money.

If your AWS account is on the *Free plan*, note that AWS closes such an account
after six months or when its credits run out. Upgrade it before then.

## 2. Put the API on Lambda

1. In the AWS console choose the region **Asia Pacific (Mumbai) ap-south-1**
   at the top right.
2. Open **CloudShell** (the `>_` icon in the top bar) and wait for the prompt.
3. Run:

   ```bash
   git clone https://github.com/Ash-0002/utsushi.git
   cd utsushi
   bash scripts/deploy-aws.sh
   ```

4. Answer the questions. Secrets do not show while you paste. Skip R2 or Resend
   with Enter if you do not have them yet.

It ends with **"It works, and it can reach the database"** and a list of values
for Amplify. Keep the window open, or show the list again any time with
`bash scripts/deploy-aws.sh amplify`.

## 3. Create the admin logins

```bash
bash scripts/deploy-aws.sh admin you@example.com "Your Name"
```

It asks for a password. Do it again for Ashish. Never run `cmd/seed` here: it
fills the shop with sample products.

## 4. Put the site on Amplify

1. Open **Amplify** in the console, still in Mumbai, and choose **Deploy from
   GitHub**.
2. Allow access to the `utsushi` repository only, then pick it and the `main`
   branch.
3. Set **Root directory** to `frontend`. This one matters: the repository also
   holds the Go code.
4. Leave the framework and the commands as they are.
5. Add the environment variables the script printed:

   | Name | Value |
   | --- | --- |
   | `API_INTERNAL_URL` | the Lambda address |
   | `SITE_PROXY_SECRET` | the long value; mark it **secret** |
   | `NEXT_PUBLIC_MEDIA_BASE_URL` | your R2 public address (leave out if you skipped R2) |
   | `NEXT_PUBLIC_WHATSAPP` | your number, like `919999999999` |

   Do **not** add `NEXT_PUBLIC_API_URL`.
6. Choose **Create and Deploy**. Copy the site address it gives you.

## 5. Introduce the two to each other

1. In CloudShell, with your own address:

   ```bash
   bash scripts/deploy-aws.sh site https://YOUR-ADDRESS.amplify.app
   ```

   It also asks for the PayU test key and salt. Enter skips them.
2. In Amplify, add `NEXT_PUBLIC_SITE_URL` with the same address, then redeploy.
3. In Cloudflare R2, add the address to the CORS rule of both buckets
   (`docs/R2_SETUP.md`), or photo uploads from the admin will fail.
4. In PayU's dashboard, set the webhook to
   `https://YOUR-ADDRESS.amplify.app/api/v1/payments/payu/webhook`.

## 6. Check it

- [ ] The home page opens and shows products once you have added some.
- [ ] `/admin/login` works, and stays logged in after a refresh.
- [ ] A product photo uploads.
- [ ] A test order arrives in the admin and by email.
- [ ] A PayU test payment comes back as paid.
- [ ] Visitor addresses are right: type a wrong admin password once, then run
      `aws logs tail /aws/lambda/utsushi-api --since 5m | grep '"ip"'`.
      It should show your own address (search "what is my ip"). If it shows
      something else, set `SITE_PROXY_HOPS` to `2` in Amplify and redeploy.
      Until it is right, visitors may share one limit on orders per ten minutes.

## Later

| To do this | Do this |
| --- | --- |
| Change the site | `git push`. Amplify rebuilds it. |
| Change the API | `git push`, then in CloudShell: `cd utsushi && git pull && bash scripts/deploy-aws.sh` |
| Change one setting | `bash scripts/deploy-aws.sh set RESEND_API_KEY` |
| See errors | `aws logs tail /aws/lambda/utsushi-api --since 1h` |

R2 needs six settings and Resend three, so if you skipped them, set each with
`set`: `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET`,
`R2_PRIVATE_BUCKET`, `R2_PUBLIC_BASE_URL`; `ORDER_ALERT_TO`, `ORDER_ALERT_FROM`,
then `RESEND_API_KEY` last.

If CloudShell says `utsushi` does not exist, its folder was cleared. Clone it
again; your settings are safe in Lambda.

**Limits worth knowing.** Amplify's Basic plan includes 5 vCPU-hours a month,
builds included. When they run out the site's live pages pause until the next
month, so group small changes into one push. Prices in the admin show on the
site within five minutes, because pages are cached for that long.
