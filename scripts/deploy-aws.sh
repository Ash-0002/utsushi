#!/usr/bin/env bash
# Puts the Go API on AWS Lambda. Made to be run in AWS CloudShell, which is a
# terminal inside the AWS website that is already signed in as you.
# The full walkthrough is docs/DEPLOY_AWS.md.
#
#   bash scripts/deploy-aws.sh                   first time, and after code changes
#   bash scripts/deploy-aws.sh site <address>    tell the API the site's address, add PayU
#   bash scripts/deploy-aws.sh set NAME          change one setting (asks for the value)
#   bash scripts/deploy-aws.sh admin <email> "<name>"   create an admin login
#   bash scripts/deploy-aws.sh amplify           show the values Amplify needs
#
# Settings live only in the Lambda function. Nothing secret is written to this
# folder, and typed secrets are not shown on screen.
set -euo pipefail
umask 077

export AWS_REGION="${UTSUSHI_REGION:-ap-south-1}" AWS_DEFAULT_REGION="${UTSUSHI_REGION:-ap-south-1}" AWS_PAGER=""
FN="${UTSUSHI_FUNCTION:-utsushi-api}"
ROLE="$FN-role"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
VARS="$WORK/vars.json"

say() { printf '\n==> %s\n' "$*"; }
die() { printf '\nStopped: %s\n' "$*" >&2; exit 1; }

command -v aws >/dev/null || die "the aws command is missing. Run this in AWS CloudShell."
command -v jq >/dev/null || die "the jq command is missing. Run this in AWS CloudShell."
aws sts get-caller-identity >/dev/null || die "not signed in to AWS."

exists() { aws lambda get-function --function-name "$FN" >/dev/null 2>&1; }

load_vars() {
  if exists; then
    aws lambda get-function-configuration --function-name "$FN" \
      --query 'Environment.Variables' --output json | jq 'if . == null then {} else . end' >"$VARS"
  else
    echo '{}' >"$VARS"
  fi
}
has() { jq -e --arg k "$1" '(.[$k] // "") != ""' "$VARS" >/dev/null; }
value() { jq -r --arg k "$1" '.[$k] // ""' "$VARS"; }
# The value goes in through the environment, not the command line, where other
# programs could read it.
put() {
  V="$2" jq --arg k "$1" '.[$k] = env.V' "$VARS" >"$VARS.new"
  mv "$VARS.new" "$VARS"
}

# ask NAME "question" [secret] [optional]
ask() {
  local name="$1" question="$2" kind="${3:-plain}" need="${4:-required}" answer=""
  has "$name" && return 0
  while :; do
    if [ "$kind" = secret ]; then
      read -rsp "$question: " answer; echo
    else
      read -rp "$question: " answer
    fi
    # Pasting often brings a stray space or quote with it.
    answer="$(printf '%s' "$answer" | sed -e 's/^[[:space:]"'\'']*//' -e 's/[[:space:]"'\'']*$//')"
    if [ -n "$answer" ]; then put "$name" "$answer"; return 0; fi
    [ "$need" = optional ] && return 0
    echo "This one is needed."
  done
}

ensure_go() {
  if command -v go >/dev/null; then return; fi
  if [ ! -x /tmp/go/bin/go ]; then
    say "Getting Go (one time, about a minute)"
    local arch; case "$(uname -m)" in aarch64|arm64) arch=arm64 ;; *) arch=amd64 ;; esac
    curl -fsSL "https://go.dev/dl/go1.24.7.linux-$arch.tar.gz" | tar -xz -C /tmp
  fi
  export PATH="/tmp/go/bin:$PATH"
}
# CloudShell keeps only 1 GB in the home folder, so build files go in /tmp.
export GOPATH="${GOPATH:-/tmp/gopath}" GOCACHE="${GOCACHE:-/tmp/gocache}" GOTOOLCHAIN=local

# Runs one of the backend's own tools with the function's settings.
with_vars() {
  (
    while IFS= read -r -d '' line; do export "${line?}"; done \
      < <(jq -j 'to_entries[] | "\(.key)=\(.value)\u0000"' "$VARS")
    cd "$ROOT/backend"
    "$@"
  )
}

save_vars() {
  jq -n --arg fn "$FN" --slurpfile v "$VARS" \
    '{FunctionName: $fn, Environment: {Variables: $v[0]}}' >"$WORK/config.json"
  aws lambda update-function-configuration --cli-input-json "file://$WORK/config.json" >/dev/null
  aws lambda wait function-updated-v2 --function-name "$FN"
}

api_url() {
  aws lambda get-function-url-config --function-name "$FN" --query FunctionUrl --output text | sed 's#/*$##'
}

check_api() {
  say "Checking that the API answers"
  local url; url="$(api_url)"
  for _ in 1 2 3 4 5 6; do
    if curl -fsS -m 25 -o /dev/null "$url/health"; then echo "It works, and it can reach the database."; return; fi
    sleep 5
  done
  echo "No answer yet. The reason is in the log:"
  aws logs tail "/aws/lambda/$FN" --since 5m --format short 2>/dev/null | tail -15 || true
  die "the API did not answer."
}

show_amplify() {
  cat <<TXT

Amplify needs these environment variables (docs/DEPLOY_AWS.md, step 4):

  API_INTERNAL_URL             $(api_url)
  SITE_PROXY_SECRET            $(value SITE_PROXY_SECRET)      <- mark as secret
  NEXT_PUBLIC_MEDIA_BASE_URL   $(value R2_PUBLIC_BASE_URL)
  NEXT_PUBLIC_WHATSAPP         $(value WHATSAPP_NUMBER)

SITE_PROXY_SECRET is a password. Do not post it anywhere.
TXT
}

deploy() {
  load_vars
  if ! has DATABASE_URL; then
    say "A few questions. Secrets stay hidden while you paste them."
  fi
  put APP_ENV production
  has JWT_SECRET || put JWT_SECRET "$(openssl rand -hex 32)"
  has SITE_PROXY_SECRET || put SITE_PROXY_SECRET "$(openssl rand -hex 32)"
  local first=no; has DATABASE_URL || first=yes
  ask DATABASE_URL "Neon connection string (the one WITHOUT -pooler)" secret
  ask WHATSAPP_NUMBER "WhatsApp number with 91 in front, digits only"
  if [ "$first" = yes ]; then
    echo; echo "Cloudflare R2, for photos. Press Enter on the first one to skip R2 for now."
    ask R2_ACCOUNT_ID "R2 account ID" plain optional
    if has R2_ACCOUNT_ID; then
      ask R2_ACCESS_KEY_ID "R2 access key ID" secret
      ask R2_SECRET_ACCESS_KEY "R2 secret access key" secret
      ask R2_BUCKET "R2 public bucket name"
      ask R2_PRIVATE_BUCKET "R2 private bucket name"
      ask R2_PUBLIC_BASE_URL "R2 public address (https://pub-....r2.dev)"
    fi
    echo; echo "Resend, for order emails. Press Enter to skip for now."
    ask RESEND_API_KEY "Resend API key" secret optional
    if has RESEND_API_KEY; then
      ask ORDER_ALERT_TO "Send order emails to"
      has ORDER_ALERT_FROM || put ORDER_ALERT_FROM "Utsushi <onboarding@resend.dev>"
    fi
  fi

  ensure_go
  say "Building the API"
  (
    cd "$ROOT/backend"
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -tags lambda.norpc -ldflags='-s -w' -o "$WORK/bootstrap" ./cmd/lambda
    CGO_ENABLED=0 go build -trimpath -o "$WORK/migrate" ./cmd/migrate
  )
  chmod 755 "$WORK/bootstrap"
  (cd "$WORK" && zip -qX api.zip bootstrap)

  say "Updating the database tables"
  with_vars "$WORK/migrate" up

  if exists; then
    say "Updating the function"
    save_vars
    aws lambda update-function-code --function-name "$FN" --zip-file "fileb://$WORK/api.zip" >/dev/null
    aws lambda wait function-updated-v2 --function-name "$FN"
  else
    say "Creating the function"
    if ! aws iam get-role --role-name "$ROLE" >/dev/null 2>&1; then
      aws iam create-role --role-name "$ROLE" --assume-role-policy-document \
        '{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"lambda.amazonaws.com"},"Action":"sts:AssumeRole"}]}' >/dev/null
    fi
    # Permission to write its own log, and nothing else.
    aws iam attach-role-policy --role-name "$ROLE" \
      --policy-arn arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole
    local arn; arn="$(aws iam get-role --role-name "$ROLE" --query Role.Arn --output text)"
    jq -n --arg fn "$FN" --arg role "$arn" --slurpfile v "$VARS" '{
      FunctionName: $fn, Role: $role, Runtime: "provided.al2023", Handler: "bootstrap",
      Architectures: ["arm64"], MemorySize: 512, Timeout: 30, Environment: {Variables: $v[0]}
    }' >"$WORK/create.json"
    # A new role takes a few seconds to be usable.
    local ok=no
    for _ in 1 2 3 4 5 6 7 8; do
      if aws lambda create-function --cli-input-json "file://$WORK/create.json" \
        --zip-file "fileb://$WORK/api.zip" >/dev/null 2>"$WORK/err"; then ok=yes; break; fi
      grep -q "cannot be assumed" "$WORK/err" || break
      sleep 5
    done
    [ "$ok" = yes ] || die "$(cat "$WORK/err")"
    aws lambda wait function-active-v2 --function-name "$FN"
  fi

  # Each of these is safe to repeat, so a half-finished first run mends itself.
  if ! aws lambda get-function-url-config --function-name "$FN" >/dev/null 2>&1; then
    aws lambda create-function-url-config --function-name "$FN" --auth-type NONE >/dev/null
  fi
  local policy; policy="$(aws lambda get-policy --function-name "$FN" --query Policy --output text 2>/dev/null || true)"
  if ! grep -q PublicUrl <<<"$policy"; then
    aws lambda add-permission --function-name "$FN" --statement-id PublicUrl \
      --action lambda:InvokeFunctionUrl --principal '*' --function-url-auth-type NONE >/dev/null
  fi
  if ! grep -q PublicInvoke <<<"$policy"; then
    aws lambda add-permission --function-name "$FN" --statement-id PublicInvoke \
      --action lambda:InvokeFunction --principal '*' --invoked-via-function-url >/dev/null
  fi
  aws logs create-log-group --log-group-name "/aws/lambda/$FN" >/dev/null 2>&1 || true
  aws logs put-retention-policy --log-group-name "/aws/lambda/$FN" --retention-in-days 14

  check_api
  show_amplify
}

need_function() { exists || die "the API is not on AWS yet. Run: bash scripts/deploy-aws.sh"; load_vars; }

case "${1:-deploy}" in
  deploy) deploy ;;
  site)
    need_function
    site="$(printf '%s' "${2:-}" | sed 's#/*$##')"
    [[ "$site" =~ ^https://[A-Za-z0-9.-]+$ ]] || die "give the site's address, like: bash scripts/deploy-aws.sh site https://main.example.amplify.app"
    put PUBLIC_SITE_URL "$site"; put ADMIN_BASE_URL "$site"; put CORS_ORIGINS "$site"
    echo "PayU test keys. Press Enter to skip; checkout then offers only WhatsApp and the UPI QR."
    ask PAYU_KEY "PayU key" secret optional
    if has PAYU_KEY; then
      ask PAYU_SALT "PayU salt (32 characters, v1)" secret
      has PAYU_MODE || put PAYU_MODE test
      has PAYU_METHODS || put PAYU_METHODS upi
    fi
    save_vars; check_api
    echo; echo "Done. PayU webhook address: $site/api/v1/payments/payu/webhook" ;;
  set)
    need_function
    [[ "${2:-}" =~ ^[A-Z][A-Z0-9_]+$ ]] || die "say which setting, like: bash scripts/deploy-aws.sh set RESEND_API_KEY"
    put "$2" ""; ask "$2" "New value for $2" secret
    save_vars; check_api ;;
  admin)
    need_function
    [ -n "${2:-}" ] && [ -n "${3:-}" ] || die "give an email and a name, like: bash scripts/deploy-aws.sh admin you@example.com \"Your Name\""
    ensure_go
    with_vars go run ./cmd/admin create -email "$2" -name "$3" ;;
  amplify) need_function; show_amplify ;;
  *) die "unknown command '$1'. The commands are listed at the top of scripts/deploy-aws.sh." ;;
esac
