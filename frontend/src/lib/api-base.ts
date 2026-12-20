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
 */
const LOCAL_API = 'http://localhost:8080';

export const API_BASE_URL: string =
  typeof window === 'undefined'
    ? process.env.API_INTERNAL_URL || process.env.NEXT_PUBLIC_API_URL || LOCAL_API
    : (process.env.NEXT_PUBLIC_API_URL ?? LOCAL_API);
