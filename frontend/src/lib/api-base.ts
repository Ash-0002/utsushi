/**
 * Where API calls go.
 *
 * Browser: NEXT_PUBLIC_API_URL. Locally that is http://localhost:8080. When
 * deployed, the Go server also serves the site, so the browser talks to its
 * own origin and the variable is set to an empty string, which makes every
 * URL relative. `??` rather than `||` is deliberate: an empty string is a
 * real answer here, not a missing value.
 *
 * Server (pages rendering inside the container): a relative URL means nothing
 * to Node's fetch, so API_INTERNAL_URL gives the API's address on the loopback
 * interface. It is read at run time and is never sent to a browser.
 *
 * On Amplify the API is on another host. NEXT_PUBLIC_API_URL is left unset, so
 * the browser still calls its own address, src/app/api/v1/[...path]/route.ts
 * passes the call on, and API_INTERNAL_URL is where to.
 */
const LOCAL_API = 'http://localhost:8080';

export const API_BASE_URL: string =
  typeof window === 'undefined'
    ? process.env.API_INTERNAL_URL || process.env.NEXT_PUBLIC_API_URL || LOCAL_API
    : (process.env.NEXT_PUBLIC_API_URL ?? (process.env.NODE_ENV === 'production' ? '' : LOCAL_API));

/**
 * Extra headers for calls made while a page renders on the server. When the
 * API is on another host, the shared secret tells it this is our own site and
 * not one very busy visitor. Always empty in a browser: the variable has no
 * NEXT_PUBLIC_ prefix, so it is not in the page code.
 */
export function serverHeaders(): Record<string, string> {
  const secret = typeof window === 'undefined' ? process.env.SITE_PROXY_SECRET : undefined;
  return secret ? { 'x-site-proxy-secret': secret } : {};
}
