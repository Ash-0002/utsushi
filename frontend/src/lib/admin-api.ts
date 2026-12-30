/**
 * The admin API client.
 *
 * Mirrors src/lib/api-client.ts: nothing throws, everything returns the same
 * discriminated ApiResult, and the response envelope is parsed in one place so
 * reads and writes cannot drift apart.
 *
 * Two things are different here, both because of cookie auth:
 *
 *  1. Every request sends `credentials: 'include'`. The access token lives in
 *     an httpOnly cookie (`uts_at`, 15 min) and the refresh token in another
 *     (`uts_rt`, 30 days). JavaScript cannot read either, so "am I logged in?"
 *     is only ever answered by a 401 from the server — never by looking for a
 *     cookie.
 *  2. A 401 triggers one silent refresh and one replay. See `attemptRefresh`.
 */

import { API_BASE_URL } from '@/lib/api-base';
import type { SignInput, SignedUpload } from '@/lib/upload';
import type {
  AdminDashboard,
  AdminInstagramPost,
  AdminPromo,
  InstagramWrite,
  PromoWrite,
  AdminOrderEnvelope,
  AdminOrderListItem,
  AdminProduct,
  AdminQuote,
  AdminSettings,
  AdminUser,
  CategoryWrite,
  LoginBody,
  ManualOrderWrite,
  OrderListQuery,
  PaymentChangeBody,
  ProductListQuery,
  ProductWrite,
  QuoteStatus,
  QuoteWrite,
  SourceCount,
  StatusChangeBody,
} from '@/types/admin';
import type { ApiErrorBody, ApiErrorEnvelope, Category, Envelope, PageMeta } from '@/types';


const ADMIN_PREFIX = '/api/v1/admin';

const DEFAULT_TIMEOUT_MS = 8000;

/**
 * Same shape as ApiResult in src/lib/api-client.ts, with two extra hints the
 * admin screens need: `loggedOut` (the refresh failed too, so show the login
 * page) and `retryAfterSeconds` (from a 429's Retry-After header).
 */
export type ApiResult<T> =
  | { ok: true; data: T; meta?: PageMeta }
  | { ok: false; error: ApiErrorBody; loggedOut?: boolean; retryAfterSeconds?: number };

export interface RequestOptions {
  signal?: AbortSignal;
  timeoutMs?: number;
}

type Json = Record<string, unknown> | unknown[];

function isErrorEnvelope(body: unknown): body is ApiErrorEnvelope {
  if (typeof body !== 'object' || body === null) return false;
  const candidate = (body as { error?: unknown }).error;
  return typeof candidate === 'object' && candidate !== null && 'message' in candidate;
}

function fallbackError(status: number, requestId: string | null): ApiErrorBody {
  const suffix = requestId ? ` (request ${requestId})` : '';
  if (status === 401) return { code: 'UNAUTHENTICATED', message: `Your session has ended${suffix}.` };
  if (status === 403) return { code: 'FORBIDDEN', message: `This account cannot do that${suffix}.` };
  if (status === 404) return { code: 'NOT_FOUND', message: `Not found${suffix}` };
  if (status === 409) return { code: 'CONFLICT', message: `That change conflicts with the current state${suffix}.` };
  if (status === 429) return { code: 'RATE_LIMITED', message: `Too many attempts${suffix}.` };
  return {
    code: status >= 500 ? 'INTERNAL' : 'BAD_REQUEST',
    message: `The server returned ${status}${suffix}.`,
  };
}

function networkError(err: unknown): ApiErrorBody {
  const reason = err instanceof Error ? err.message : 'Unknown network failure';
  return { code: 'NETWORK', message: `Could not reach the shop API. ${reason}` };
}

function buildQuery(query: Record<string, unknown> | undefined): string {
  if (!query) return '';
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null || value === '') continue;
    if (Array.isArray(value)) {
      for (const item of value) {
        if (item === undefined || item === null || item === '') continue;
        params.append(key, String(item));
      }
      continue;
    }
    params.set(key, String(value));
  }
  const qs = params.toString();
  return qs ? `?${qs}` : '';
}

function retryAfterSeconds(response: Response): number | undefined {
  const header = response.headers.get('Retry-After');
  if (!header) return undefined;
  const seconds = Number.parseInt(header.trim(), 10);
  if (Number.isFinite(seconds) && seconds >= 0) return seconds;
  // Retry-After may also be an HTTP date.
  const when = Date.parse(header);
  if (Number.isNaN(when)) return undefined;
  return Math.max(0, Math.round((when - Date.now()) / 1000));
}

async function readEnvelope<T>(response: Response): Promise<ApiResult<T>> {
  const requestId = response.headers.get('X-Request-Id');

  let body: unknown = null;
  try {
    const text = await response.text();
    body = text ? (JSON.parse(text) as unknown) : null;
  } catch {
    body = null;
  }

  if (!response.ok) {
    const error = isErrorEnvelope(body) ? body.error : fallbackError(response.status, requestId);
    const after = response.status === 429 ? retryAfterSeconds(response) : undefined;
    return after === undefined ? { ok: false, error } : { ok: false, error, retryAfterSeconds: after };
  }

  // 204 and friends: a mutation that returns nothing is still a success.
  if (response.status === 204 || body === null) {
    return { ok: true, data: undefined as T };
  }

  if (typeof body !== 'object' || !('data' in body)) {
    return {
      ok: false,
      error: { code: 'INTERNAL', message: 'The API returned a body without a data envelope.' },
    };
  }

  const envelope = body as Envelope<T>;
  return envelope.meta
    ? { ok: true, data: envelope.data, meta: envelope.meta }
    : { ok: true, data: envelope.data };
}

/* ------------------------------------------------------- silent refresh */

let refreshInFlight: Promise<boolean> | null = null;

/** POST /admin/auth/refresh. Never retried, never refresh-wrapped itself. */
async function performRefresh(): Promise<boolean> {
  try {
    // This module is the second (and last) place allowed to call fetch; see the
    // override in .eslintrc.json.
    const response = await fetch(`${API_BASE_URL}${ADMIN_PREFIX}/auth/refresh`, {
      method: 'POST',
      headers: { Accept: 'application/json' },
      credentials: 'include',
      cache: 'no-store',
      signal: AbortSignal.timeout(DEFAULT_TIMEOUT_MS),
    });
    return response.ok;
  } catch {
    return false;
  }
}

/**
 * Several requests can fail with 401 in the same tick — the shell, the badge
 * counts and a list, say. They must share one refresh, not fire five and have
 * token rotation revoke the family as a reuse attack. The in-flight promise is
 * the whole guard.
 */
function attemptRefresh(): Promise<boolean> {
  if (refreshInFlight) return refreshInFlight;
  const pending = performRefresh().finally(() => {
    if (refreshInFlight === pending) refreshInFlight = null;
  });
  refreshInFlight = pending;
  return pending;
}

/** Test seam / logout cleanup: forget any shared refresh attempt. */
export function resetRefreshState(): void {
  refreshInFlight = null;
}

/* -------------------------------------------------------------- transport */

interface SendOptions extends RequestOptions {
  method?: string;
  query?: Record<string, unknown>;
  body?: Json;
  /** Login and refresh opt out: a 401 there is the answer, not a hint to retry. */
  allowRefresh?: boolean;
}

async function send<T>(path: string, options: SendOptions = {}): Promise<ApiResult<T>> {
  const { method = 'GET', query, body, allowRefresh = true } = options;
  const url = `${API_BASE_URL}${ADMIN_PREFIX}${path}${buildQuery(query)}`;
  const timeoutMs = options.timeoutMs ?? DEFAULT_TIMEOUT_MS;

  const init: RequestInit = {
    method,
    headers: body
      ? { Accept: 'application/json', 'Content-Type': 'application/json' }
      : { Accept: 'application/json' },
    // Cookie auth: without this the browser sends no uts_at and every call 401s.
    credentials: 'include',
    cache: 'no-store',
    signal: options.signal ?? AbortSignal.timeout(timeoutMs),
    ...(body ? { body: JSON.stringify(body) } : {}),
  };

  let response: Response;
  try {
    // Admin calls need cookies and the refresh wrapper, neither of which the
    // storefront client models.
    response = await fetch(url, init);
  } catch (err) {
    return { ok: false, error: networkError(err) };
  }

  if (response.status !== 401 || !allowRefresh) {
    return readEnvelope<T>(response);
  }

  // One refresh, one replay, then give up. Anything more is an infinite loop.
  const refreshed = await attemptRefresh();
  if (!refreshed) {
    return {
      ok: false,
      error: { code: 'UNAUTHENTICATED', message: 'Your session has ended. Sign in again.' },
      loggedOut: true,
    };
  }

  let replay: Response;
  try {
    // Replay of the original request after a successful silent refresh.
    replay = await fetch(url, {
      ...init,
      signal: options.signal ?? AbortSignal.timeout(timeoutMs),
    });
  } catch (err) {
    return { ok: false, error: networkError(err) };
  }

  if (replay.status === 401) {
    return {
      ok: false,
      error: { code: 'UNAUTHENTICATED', message: 'Your session has ended. Sign in again.' },
      loggedOut: true,
    };
  }
  return readEnvelope<T>(replay);
}

/* ------------------------------------------------------------------- auth */

/** POST /admin/auth/login. 401 message comes from the server verbatim. */
export function login(body: LoginBody): Promise<ApiResult<AdminUser>> {
  return send<AdminUser>('/auth/login', {
    method: 'POST',
    body: { email: body.email, password: body.password },
    allowRefresh: false,
  });
}

/** GET /admin/auth/me. Gates the shell; a 401 here means "show login". */
export function getMe(options: RequestOptions = {}): Promise<ApiResult<AdminUser>> {
  return send<AdminUser>('/auth/me', options);
}

/** POST /admin/auth/logout. Revokes every live token for the account. */
export async function logout(): Promise<ApiResult<void>> {
  const result = await send<void>('/auth/logout', { method: 'POST', allowRefresh: false });
  resetRefreshState();
  return result;
}

/** POST /admin/auth/password. Revokes every other session on success. */
export function changePassword(
  currentPassword: string,
  newPassword: string,
): Promise<ApiResult<void>> {
  return send<void>('/auth/password', {
    method: 'POST',
    body: { currentPassword, newPassword },
  });
}

/* -------------------------------------------------------------- dashboard */

export function getDashboard(options: RequestOptions = {}): Promise<ApiResult<AdminDashboard>> {
  return send<AdminDashboard>('/dashboard', options);
}

/* ----------------------------------------------------------------- orders */

export function listOrders(
  query: OrderListQuery = {},
  options: RequestOptions = {},
): Promise<ApiResult<AdminOrderListItem[]>> {
  return send<AdminOrderListItem[]>('/orders', {
    query: query as Record<string, unknown>,
    ...options,
  });
}

export function getOrder(
  id: string,
  options: RequestOptions = {},
): Promise<ApiResult<AdminOrderEnvelope>> {
  return send<AdminOrderEnvelope>(`/orders/${encodeURIComponent(id)}`, options);
}

/**
 * PATCH /admin/orders/:id/status. The UI only offers the moves the server
 * listed in `allowedTransitions`, so a 409 INVALID_TRANSITION here means the
 * order moved under us — refetch and show the fresh state.
 */
export function setOrderStatus(
  id: string,
  body: StatusChangeBody,
): Promise<ApiResult<AdminOrderEnvelope>> {
  return send<AdminOrderEnvelope>(`/orders/${encodeURIComponent(id)}/status`, {
    method: 'PATCH',
    body: { to: body.to, ...(body.note ? { note: body.note } : {}) },
  });
}

/** PATCH /admin/orders/:id/payment — how a manual UPI transfer is marked paid. */
export function setOrderPayment(
  id: string,
  body: PaymentChangeBody,
): Promise<ApiResult<AdminOrderEnvelope>> {
  return send<AdminOrderEnvelope>(`/orders/${encodeURIComponent(id)}/payment`, {
    method: 'PATCH',
    body: {
      paymentStatus: body.paymentStatus,
      ...(body.paymentRef ? { paymentRef: body.paymentRef } : {}),
    },
  });
}

/**
 * POST /admin/orders/:id/payment/recheck — asks PayU what happened to the
 * order's unsettled payments and applies the answer. The cure for a customer
 * who says they paid while the order still says pending.
 */
export function recheckOrderPayment(id: string): Promise<ApiResult<AdminOrderEnvelope>> {
  return send<AdminOrderEnvelope>(`/orders/${encodeURIComponent(id)}/payment/recheck`, {
    method: 'POST',
    timeoutMs: 20000,
  });
}

/** POST /admin/orders — an order the owner enters by hand. */
export function createOrder(body: ManualOrderWrite): Promise<ApiResult<AdminOrderEnvelope>> {
  return send<AdminOrderEnvelope>('/orders', { method: 'POST', body: body as unknown as Json });
}

/** GET /admin/orders/sources — source tags in use, busiest first. */
export function listOrderSources(options: RequestOptions = {}): Promise<ApiResult<SourceCount[]>> {
  return send<SourceCount[]>('/orders/sources', options);
}

/** PATCH /admin/orders/:id/items/:itemId — tick a line on or off the checklist. */
export function setOrderItemDone(
  orderId: string,
  itemId: string,
  isDone: boolean,
): Promise<ApiResult<AdminOrderEnvelope>> {
  return send<AdminOrderEnvelope>(
    `/orders/${encodeURIComponent(orderId)}/items/${encodeURIComponent(itemId)}`,
    { method: 'PATCH', body: { isDone } },
  );
}

export function setOrderNote(id: string, note: string): Promise<ApiResult<AdminOrderEnvelope>> {
  return send<AdminOrderEnvelope>(`/orders/${encodeURIComponent(id)}/note`, {
    method: 'PATCH',
    body: { note },
  });
}

/* --------------------------------------------------------------- products */

export function listProducts(
  query: ProductListQuery = {},
  options: RequestOptions = {},
): Promise<ApiResult<AdminProduct[]>> {
  return send<AdminProduct[]>('/products', {
    query: query as Record<string, unknown>,
    ...options,
  });
}

export function getProduct(
  id: string,
  options: RequestOptions = {},
): Promise<ApiResult<AdminProduct>> {
  return send<AdminProduct>(`/products/${encodeURIComponent(id)}`, options);
}

export function createProduct(body: ProductWrite): Promise<ApiResult<AdminProduct>> {
  return send<AdminProduct>('/products', { method: 'POST', body: body as unknown as Json });
}

/** PATCH is partial; variants and media are replaced wholesale when supplied. */
export function updateProduct(
  id: string,
  body: Partial<ProductWrite>,
): Promise<ApiResult<AdminProduct>> {
  return send<AdminProduct>(`/products/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: body as unknown as Json,
  });
}

/** Soft delete: sets deleted_at. Rows referenced by orders are never removed. */
export function deleteProduct(id: string): Promise<ApiResult<void>> {
  return send<void>(`/products/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export function restoreProduct(id: string): Promise<ApiResult<AdminProduct>> {
  return send<AdminProduct>(`/products/${encodeURIComponent(id)}/restore`, { method: 'POST' });
}

/* ------------------------------------------------------------- categories */

export function listCategories(
  options: RequestOptions = {},
): Promise<ApiResult<Category[]>> {
  return send<Category[]>('/categories', options);
}

export function createCategory(body: CategoryWrite): Promise<ApiResult<Category>> {
  return send<Category>('/categories', { method: 'POST', body: body as unknown as Json });
}

export function updateCategory(
  id: string,
  body: Partial<CategoryWrite>,
): Promise<ApiResult<Category>> {
  return send<Category>(`/categories/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: body as unknown as Json,
  });
}

/** 409 while live products still reference the category — reassign first. */
export function deleteCategory(id: string): Promise<ApiResult<void>> {
  return send<void>(`/categories/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/* ----------------------------------------------------------------- quotes */

export function listQuotes(
  query: { status?: QuoteStatus | ''; page?: number; limit?: number } = {},
  options: RequestOptions = {},
): Promise<ApiResult<AdminQuote[]>> {
  return send<AdminQuote[]>('/quotes', { query: query as Record<string, unknown>, ...options });
}

export function getQuote(id: string, options: RequestOptions = {}): Promise<ApiResult<AdminQuote>> {
  return send<AdminQuote>(`/quotes/${encodeURIComponent(id)}`, options);
}

export function updateQuote(id: string, body: QuoteWrite): Promise<ApiResult<AdminQuote>> {
  return send<AdminQuote>(`/quotes/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: body as unknown as Json,
  });
}

/* --------------------------------------------------------------- settings */

export function getSettings(options: RequestOptions = {}): Promise<ApiResult<AdminSettings>> {
  return send<AdminSettings>('/settings', options);
}

/** PUT takes a partial map and upserts. An unknown key is a 422, not a no-op. */
export function putSettings(patch: AdminSettings): Promise<ApiResult<AdminSettings>> {
  return send<AdminSettings>('/settings', { method: 'PUT', body: patch as Json });
}

/* ------------------------------------------------------------------ media */

// Product images are entered as URLs in the product form. There is no upload
// helper here on purpose: POST /api/v1/uploads/sign does not exist yet (see
// docs/STORAGE_AND_MEDIA.md), and a helper that calls a route returning 404
// is worse than no helper, because the next person to wire a file picker
// would spend an afternoon on it before finding out.

/* ---------------------------------------------------------------- uploads */

/** Sign an upload of a product image into the public bucket. Admin only. */
export function signProductImage(body: SignInput): Promise<ApiResult<SignedUpload>> {
  return send<SignedUpload>('/uploads/sign', { method: 'POST', body: body as unknown as Json });
}

/* -------------------------------------------------------------- instagram */

export function listInstagramPosts(
  options: RequestOptions = {},
): Promise<ApiResult<AdminInstagramPost[]>> {
  return send<AdminInstagramPost[]>('/instagram', options);
}

export function createInstagramPost(body: InstagramWrite): Promise<ApiResult<AdminInstagramPost>> {
  return send<AdminInstagramPost>('/instagram', { method: 'POST', body: body as unknown as Json });
}

export function updateInstagramPost(
  id: string,
  body: Partial<InstagramWrite>,
): Promise<ApiResult<AdminInstagramPost>> {
  return send<AdminInstagramPost>(`/instagram/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: body as unknown as Json,
  });
}

export function deleteInstagramPost(id: string): Promise<ApiResult<void>> {
  return send<void>(`/instagram/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/* ------------------------------------------------------------------ promos */

export function listPromos(options: RequestOptions = {}): Promise<ApiResult<AdminPromo[]>> {
  return send<AdminPromo[]>('/promos', options);
}

export function createPromo(body: PromoWrite): Promise<ApiResult<AdminPromo>> {
  return send<AdminPromo>('/promos', { method: 'POST', body: body as unknown as Json });
}

export function updatePromo(id: string, body: PromoWrite): Promise<ApiResult<AdminPromo>> {
  return send<AdminPromo>(`/promos/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: body as unknown as Json,
  });
}

/** 409 once an order has used the code: switch it off instead. */
export function deletePromo(id: string): Promise<ApiResult<void>> {
  return send<void>(`/promos/${encodeURIComponent(id)}`, { method: 'DELETE' });
}
