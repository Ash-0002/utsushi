#!/bin/sh
# Starts the whole shop inside one container:
#   - the Go server, which is the public front door on $PORT
#   - the Next.js storefront, on the loopback interface only
# Render gives a web service exactly one public port, which is why they share.
set -eu

PORT="${PORT:-10000}"
export PORT

cd /app

# Migrations are transactional and recorded in schema_migrations, so running
# them on every start is safe and means a deploy can never forget one. If the
# database is unreachable this stops the container with the reason in the log.
if [ "${RUN_MIGRATIONS:-true}" = "true" ]; then
  /app/bin/migrate up
fi

# Set before the storefront starts, or it inherits neither: the storefront
# reads API_INTERNAL_URL to reach the API from inside the container.
export FRONTEND_UPSTREAM="http://127.0.0.1:3000"
export API_INTERNAL_URL="http://127.0.0.1:${PORT}"

# The storefront restarts itself if it ever exits, so a crash costs a second of
# 502 pages (which reload on their own) instead of a dead shop.
(
  cd /app/web
  while true; do
    HOSTNAME=127.0.0.1 PORT=3000 node server.js || true
    echo "storefront exited; restarting in 1s" >&2
    sleep 1
  done
) &

node /app/warmup.mjs &

exec /app/bin/api
