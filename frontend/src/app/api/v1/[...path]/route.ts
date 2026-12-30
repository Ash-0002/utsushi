import type { NextRequest } from 'next/server';

/**
 * Passes API calls on to the Go server when it lives at another address
 * (Amplify hosts this site, AWS Lambda hosts the API).
 *
 * The browser only ever talks to the site's own address. That is what makes
 * the admin login work: its cookie is SameSite=Lax, and a browser does not
 * send such a cookie to a different site.
 *
 * Locally the browser calls :8080 directly, and in the single-container setup
 * the Go server answers /api/v1 before Next.js sees it, so in both of those
 * this file is never reached.
 */
export const dynamic = 'force-dynamic';

// Everything the API reads. A list, so that hosting headers and anything a
// visitor invents (including the two proxy headers below) stay behind.
const REQUEST_HEADERS = [
  'accept',
  'authorization',
  'content-type',
  'cookie',
  'idempotency-key',
  'origin',
  'user-agent',
  'x-request-id',
];

// fetch has already unpacked the body, so its old size and encoding are wrong.
const DROPPED_RESPONSE_HEADERS = [
  'connection',
  'content-encoding',
  'content-length',
  'keep-alive',
  'set-cookie',
  'transfer-encoding',
];

/** The visitor's address: the entry our host's own network added, from the right. */
function visitorAddress(request: NextRequest): string {
  const hops = Number(process.env.SITE_PROXY_HOPS ?? '1') || 1;
  const entries = (request.headers.get('x-forwarded-for') ?? '')
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean);
  // Never empty: an empty value would mean "a page render, do not limit".
  return entries[entries.length - hops] ?? entries[0] ?? '0.0.0.0';
}

function unavailable(): Response {
  return Response.json(
    { error: { code: 'UNAVAILABLE', message: 'The shop is not answering just now. Please try again.' } },
    { status: 502, headers: { 'cache-control': 'no-store' } },
  );
}

async function passOn(request: NextRequest): Promise<Response> {
  const base = (process.env.API_INTERNAL_URL ?? '').replace(/\/+$/, '');
  if (!base) return unavailable();

  const headers = new Headers();
  for (const name of REQUEST_HEADERS) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  const secret = process.env.SITE_PROXY_SECRET;
  if (secret) {
    headers.set('x-site-proxy-secret', secret);
    headers.set('x-site-client-ip', visitorAddress(request));
  }

  const hasBody = request.method !== 'GET' && request.method !== 'HEAD';
  let upstream: Response;
  try {
    // The one other place fetch belongs: this is a pipe, not a caller of the API.
    // eslint-disable-next-line no-restricted-globals
    upstream = await fetch(`${base}${request.nextUrl.pathname}${request.nextUrl.search}`, {
      method: request.method,
      headers,
      body: hasBody ? await request.arrayBuffer() : undefined,
      // PayU's return answers with a redirect that the browser has to follow.
      redirect: 'manual',
      cache: 'no-store',
      signal: AbortSignal.timeout(25_000),
    });
  } catch {
    return unavailable();
  }

  const out = new Headers();
  upstream.headers.forEach((value, name) => {
    if (!DROPPED_RESPONSE_HEADERS.includes(name)) out.append(name, value);
  });
  // Two login cookies, two headers. Joined into one they would both be lost.
  for (const cookie of upstream.headers.getSetCookie()) out.append('set-cookie', cookie);
  if (!out.has('cache-control')) out.set('cache-control', 'no-store');

  const empty = upstream.status === 204 || upstream.status === 304;
  return new Response(empty ? null : upstream.body, { status: upstream.status, headers: out });
}

export {
  passOn as DELETE,
  passOn as GET,
  passOn as PATCH,
  passOn as POST,
  passOn as PUT,
};
