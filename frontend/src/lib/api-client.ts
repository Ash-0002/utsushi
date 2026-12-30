/**
 * The only module in this app that calls fetch().
 *
 * Everything returns a discriminated ApiResult instead of throwing, because
 * the storefront must render an empty state when the API is down — a server
 * component that throws takes the whole page (and the build) with it.
 */

import { API_BASE_URL, serverHeaders } from '@/lib/api-base';
import type { SignInput, SignedUpload } from '@/lib/upload';
import type {
  ApiErrorBody,
  ApiErrorEnvelope,
  Category,
  CreatedOrder,
  CreatedQuote,
  Envelope,
  InstagramPostPublic,
  NewOrderRequest,
  PageMeta,
  PayUForm,
  Product,
  ProductDetail,
  ProductQuery,
  PromoPreview,
  QuoteSubmission,
  TrackedOrder,
} from '@/types';

export { API_BASE_URL };

const API_PREFIX = '/api/v1';

/** Storefront reads are cached for five minutes, matching the page ISR window. */
export const REVALIDATE_SECONDS = 300;

const DEFAULT_TIMEOUT_MS = 8000;

export type ApiResult<T> =
  | { ok: true; data: T; meta?: PageMeta }
  | { ok: false; error: ApiErrorBody };

export interface RequestOptions {
  /** Seconds. Omit for an uncached read. */
  revalidate?: number;
  signal?: AbortSignal;
  timeoutMs?: number;
}

function isErrorEnvelope(body: unknown): body is ApiErrorEnvelope {
  if (typeof body !== 'object' || body === null) return false;
  const candidate = (body as { error?: unknown }).error;
  return typeof candidate === 'object' && candidate !== null && 'message' in candidate;
}

function fallbackError(status: number, requestId: string | null): ApiErrorBody {
  const suffix = requestId ? ` (request ${requestId})` : '';
  if (status === 404) {
    return { code: 'NOT_FOUND', message: `Not found${suffix}` };
  }
  return {
    code: status >= 500 ? 'INTERNAL' : 'BAD_REQUEST',
    message: `The server returned ${status}${suffix}.`,
  };
}

function networkError(err: unknown): ApiErrorBody {
  const reason = err instanceof Error ? err.message : 'Unknown network failure';
  return {
    code: 'NETWORK',
    message: `Could not reach the shop API. ${reason}`,
  };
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

async function request<T>(
  path: string,
  query?: Record<string, unknown>,
  options: RequestOptions = {},
): Promise<ApiResult<T>> {
  const url = `${API_BASE_URL}${API_PREFIX}${path}${buildQuery(query)}`;
  const timeoutMs = options.timeoutMs ?? DEFAULT_TIMEOUT_MS;

  let response: Response;
  try {
    response = await fetch(url, {
      method: 'GET',
      headers: { Accept: 'application/json', ...serverHeaders() },
      signal: options.signal ?? AbortSignal.timeout(timeoutMs),
      ...(options.revalidate === undefined
        ? { cache: 'no-store' as RequestCache }
        : { next: { revalidate: options.revalidate } }),
    });
  } catch (err) {
    return { ok: false, error: networkError(err) };
  }

  return readEnvelope<T>(response);
}

/**
 * Parses the shared response envelope. Extracted so reads and writes cannot
 * drift apart in how they report an error.
 */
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
    if (isErrorEnvelope(body)) return { ok: false, error: body.error };
    return { ok: false, error: fallbackError(response.status, requestId) };
  }

  if (typeof body !== 'object' || body === null || !('data' in body)) {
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

/* ------------------------------------------------------------------ reads */

/** GET /categories — active categories ordered by position, with live counts. */
export function getCategories(options: RequestOptions = {}): Promise<ApiResult<Category[]>> {
  return request<Category[]>('/categories', undefined, {
    revalidate: REVALIDATE_SECONDS,
    ...options,
  });
}

/** GET /products — paginated, filtered, sorted. */
export function getProducts(
  query: ProductQuery = {},
  options: RequestOptions = {},
): Promise<ApiResult<Product[]>> {
  return request<Product[]>('/products', query as Record<string, unknown>, {
    revalidate: REVALIDATE_SECONDS,
    ...options,
  });
}

/** GET /products/:slug — full product plus up to four related products. */
export function getProduct(
  slug: string,
  options: RequestOptions = {},
): Promise<ApiResult<ProductDetail>> {
  return request<ProductDetail>(`/products/${encodeURIComponent(slug)}`, undefined, {
    revalidate: REVALIDATE_SECONDS,
    ...options,
  });
}

/**
 * The cart stores product ids, and the public API addresses products by slug
 * only, so cart lines are priced from a single catalogue read and matched by
 * id. Fine at this scale (the catalogue is a few dozen rows at most); if the
 * catalogue outgrows one page, the API needs GET /products?ids=.
 */
export async function getProductsByIds(
  ids: readonly string[],
  options: RequestOptions = {},
): Promise<ApiResult<Product[]>> {
  if (ids.length === 0) return { ok: true, data: [] };
  // The backend accepts repeated ?ids= params, so the cart fetches exactly the
  // lines it holds instead of paging the whole catalogue and filtering locally.
  return request<Product[]>('/products', { ids: [...ids] }, {
    revalidate: options.revalidate,
    signal: options.signal,
    timeoutMs: options.timeoutMs,
  });
}

/**
 * POST /api/v1/orders.
 *
 * The body carries product ids, variant ids and quantities. It carries no
 * prices: the server recomputes every amount, and a price sent here would be
 * ignored. The idempotency key makes a double-tapped button produce one
 * order rather than two, so the caller must reuse the same key when retrying
 * the same cart.
 */
export async function createOrder(
  body: NewOrderRequest,
  idempotencyKey: string,
  options: RequestOptions = {},
): Promise<ApiResult<CreatedOrder>> {
  const url = `${API_BASE_URL}${API_PREFIX}/orders`;
  const timeoutMs = options.timeoutMs ?? DEFAULT_TIMEOUT_MS;

  let response: Response;
  try {
    response = await fetch(url, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        'Idempotency-Key': idempotencyKey,
      },
      body: JSON.stringify(body),
      cache: 'no-store',
      signal: options.signal ?? AbortSignal.timeout(timeoutMs),
    });
  } catch (err) {
    return { ok: false, error: networkError(err) };
  }
  return readEnvelope<CreatedOrder>(response);
}

/**
 * POST /api/v1/payments/payu/start — the signed form that sends the customer
 * to PayU. The phone proves the order is theirs, as it does for tracking.
 */
export async function startPayUPayment(
  orderNumber: string,
  phone: string,
  options: RequestOptions = {},
): Promise<ApiResult<PayUForm>> {
  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${API_PREFIX}/payments/payu/start`, {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ orderNumber, phone }),
      cache: 'no-store',
      signal: options.signal ?? AbortSignal.timeout(options.timeoutMs ?? DEFAULT_TIMEOUT_MS),
    });
  } catch (err) {
    return { ok: false, error: networkError(err) };
  }
  return readEnvelope<PayUForm>(response);
}

/** GET /api/v1/orders/:orderNumber. The phone must match or the API 404s. */
export function trackOrder(
  orderNumber: string,
  phone: string,
  options: RequestOptions = {},
): Promise<ApiResult<TrackedOrder>> {
  return request<TrackedOrder>(
    `/orders/${encodeURIComponent(orderNumber)}`,
    { phone },
    options,
  );
}

/**
 * POST /api/v1/quotes — the custom print request.
 *
 * multipart/form-data rather than JSON because the documented handler reads
 * form fields; a model file will ride along on the same request once
 * POST /uploads/sign exists.
 */
export async function createQuote(
  input: QuoteSubmission,
  options: RequestOptions = {},
): Promise<ApiResult<CreatedQuote>> {
  const form = new FormData();
  form.set('name', input.name);
  form.set('phone', input.phone);
  form.set('description', input.description);
  form.set('material', input.material);
  form.set('finish', input.finish);
  form.set('quantity', String(input.quantity));
  if (input.colourName) form.set('colourName', input.colourName);
  if (input.neededBy) form.set('neededBy', input.neededBy);
  if (input.fileKey) form.set('fileKey', input.fileKey);
  if (input.fileName) form.set('fileName', input.fileName);
  if (input.fileSizeBytes) form.set('fileSizeBytes', String(input.fileSizeBytes));
  for (const key of input.referenceKeys ?? []) form.append('referenceKeys', key);

  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${API_PREFIX}/quotes`, {
      method: 'POST',
      headers: { Accept: 'application/json' },
      body: form,
      cache: 'no-store',
      signal: options.signal ?? AbortSignal.timeout(options.timeoutMs ?? 12000),
    });
  } catch (err) {
    return { ok: false, error: networkError(err) };
  }
  return readEnvelope<CreatedQuote>(response);
}

/**
 * Ask the API for a one-time upload link for a customer file. No login: the
 * server rate-limits it and only ever signs into the private quote area.
 */
export async function signQuoteUpload(
  input: SignInput,
  options: RequestOptions = {},
): Promise<ApiResult<SignedUpload>> {
  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${API_PREFIX}/uploads/sign`, {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
      cache: 'no-store',
      signal: options.signal ?? AbortSignal.timeout(options.timeoutMs ?? 10000),
    });
  } catch (err) {
    return { ok: false, error: networkError(err) };
  }
  return readEnvelope<SignedUpload>(response);
}

/* --------------------------------------------------- instagram and promos */

/** GET /instagram — the posts the owner chose for the home page strip. */
export function getInstagramPosts(
  options: RequestOptions = {},
): Promise<ApiResult<InstagramPostPublic[]>> {
  return request<InstagramPostPublic[]>('/instagram', undefined, {
    revalidate: 60,
    ...options,
  });
}

/**
 * POST /promo/preview — what would this code take off a basket this size?
 *
 * Display only. The order is priced again on the server and the discount it
 * gives is whatever the server works out then, so a stale or edited preview
 * cannot change what the customer pays.
 */
export async function previewPromo(
  input: { code: string; subtotalPaise: number; phone?: string },
  options: RequestOptions = {},
): Promise<ApiResult<PromoPreview>> {
  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${API_PREFIX}/promo/preview`, {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
      cache: 'no-store',
      signal: options.signal ?? AbortSignal.timeout(options.timeoutMs ?? DEFAULT_TIMEOUT_MS),
    });
  } catch (err) {
    return { ok: false, error: networkError(err) };
  }
  return readEnvelope<PromoPreview>(response);
}
