/**
 * The response envelope from docs/API_FLOW.md.
 * Success: { data, meta? }. Failure: { error: { code, message, fields? } }.
 */

export interface Envelope<T> {
  data: T;
  meta?: PageMeta;
}

export interface PageMeta {
  page: number;
  limit: number;
  total: number;
  totalPages: number;
}

export type ApiErrorCode =
  | 'BAD_REQUEST'
  | 'UNAUTHENTICATED'
  | 'FORBIDDEN'
  | 'NOT_FOUND'
  | 'CONFLICT'
  | 'VALIDATION_FAILED'
  | 'RATE_LIMITED'
  | 'INTERNAL'
  | 'ORDERS_CLOSED'
  | 'NOT_IMPLEMENTED'
  /** Client-side only: the request never reached the API. */
  | 'NETWORK';

export interface ApiErrorBody {
  code: ApiErrorCode | string;
  message: string;
  fields?: Record<string, string>;
}

export interface ApiErrorEnvelope {
  error: ApiErrorBody;
}
