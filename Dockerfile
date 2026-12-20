# syntax=docker/dockerfile:1
#
# One image, one process tree, one public address: the Go API in front, the
# Next.js storefront behind it. See docs/DEPLOY.md for why.

# ---- Go: the API and the two admin tools ------------------------------------
FROM golang:1.24-bookworm AS api
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
 && go build -trimpath -ldflags="-s -w" -o /out/admin ./cmd/admin

# ---- Next.js: the storefront ------------------------------------------------
FROM node:22-bookworm-slim AS web
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./

# NEXT_PUBLIC_* values are written into the page code at build time, so they
# have to arrive as build arguments. Render passes every environment variable
# of the service as one. An empty NEXT_PUBLIC_API_URL is the point: the browser
# then calls its own address.
ARG NEXT_PUBLIC_API_URL=""
ARG NEXT_PUBLIC_SITE_URL=""
ARG NEXT_PUBLIC_MEDIA_BASE_URL=""
ARG NEXT_PUBLIC_WHATSAPP=""
ARG NEXT_PUBLIC_INSTAGRAM=""
# Render sets this one itself, so the site address is right with no setup.
ARG RENDER_EXTERNAL_URL=""
ENV NEXT_PUBLIC_API_URL=$NEXT_PUBLIC_API_URL \
    NEXT_PUBLIC_MEDIA_BASE_URL=$NEXT_PUBLIC_MEDIA_BASE_URL \
    NEXT_PUBLIC_WHATSAPP=$NEXT_PUBLIC_WHATSAPP \
    NEXT_PUBLIC_INSTAGRAM=$NEXT_PUBLIC_INSTAGRAM \
    NEXT_TELEMETRY_DISABLED=1
RUN export NEXT_PUBLIC_SITE_URL="${NEXT_PUBLIC_SITE_URL:-${RENDER_EXTERNAL_URL:-http://localhost:3000}}" \
 && npm run build

# ---- Runtime ----------------------------------------------------------------
FROM node:22-bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates tini \
 && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=api /out/ /app/bin/
COPY backend/migrations /app/migrations
COPY --from=web /src/frontend/.next/standalone /app/web
COPY --from=web /src/frontend/.next/static /app/web/.next/static
COPY --from=web /src/frontend/public /app/web/public
COPY docker/entrypoint.sh docker/warmup.mjs /app/

# A free instance has 512 MB. These keep the two runtimes well inside it, so
# the garbage collectors work earlier instead of the host killing the process.
ENV APP_ENV=production \
    NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    NODE_OPTIONS=--max-old-space-size=192 \
    GOMEMLIMIT=140MiB

# next start writes its image and page cache under .next/cache.
RUN chown -R node:node /app/web/.next
USER node

EXPOSE 10000
ENTRYPOINT ["/usr/bin/tini", "--", "/app/entrypoint.sh"]
