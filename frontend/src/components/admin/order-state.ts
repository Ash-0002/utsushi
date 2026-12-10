/**
 * The order state machine from docs/ARCHITECTURE.md §6, in one place.
 *
 * The admin UI renders a button only for a transition this table allows, so a
 * 409 INVALID_TRANSITION from the API means the order moved in another tab —
 * not that the operator pressed something they should not have.
 */

import type { OrderStatus, PaymentStatus } from '@/types';
import type { BadgeTone } from '@/components/ui';
import type { QuoteStatus } from '@/types/admin';

export const ORDER_STATUSES: readonly OrderStatus[] = [
  'received',
  'queued',
  'printing',
  'packed',
  'shipped',
  'delivered',
  'cancelled',
];

export const PAYMENT_STATUSES: readonly PaymentStatus[] = [
  'pending',
  'paid',
  'refunded',
  'failed',
];

/** received → queued → printing → packed → shipped → delivered, plus escapes. */
export const ORDER_TRANSITIONS: Record<OrderStatus, readonly OrderStatus[]> = {
  received: ['queued', 'cancelled'],
  queued: ['printing'],
  printing: ['packed', 'queued'],
  packed: ['shipped'],
  shipped: ['delivered', 'cancelled'],
  delivered: [],
  cancelled: [],
};

/** Statuses that still owe the customer something: the work queue. */
export const UNFULFILLED: readonly OrderStatus[] = ['received', 'queued', 'printing', 'packed'];

export function isUnfulfilled(status: OrderStatus): boolean {
  return UNFULFILLED.includes(status);
}

export function nextStatuses(status: OrderStatus): readonly OrderStatus[] {
  return ORDER_TRANSITIONS[status] ?? [];
}

/** What the button says, written from the operator's point of view. */
export function transitionLabel(from: OrderStatus, to: OrderStatus): string {
  if (from === 'received' && to === 'queued') return 'Accept & queue';
  if (from === 'printing' && to === 'queued') return 'Print failed — requeue';
  if (to === 'printing') return 'On the plate';
  if (to === 'packed') return 'Off the plate — packed';
  if (to === 'shipped') return 'Courier picked up';
  if (to === 'delivered') return 'Delivered';
  if (to === 'cancelled') return 'Cancel order';
  return `Move to ${to}`;
}

/** A transition the operator should think twice about. */
export function isDestructiveTransition(to: OrderStatus): boolean {
  return to === 'cancelled';
}

/* Design system: lime = done, cyan = in progress, amber/outline = waiting,
 * muted = cancelled. There is no amber token, so waiting uses the outline. */
const ORDER_TONES: Record<OrderStatus, BadgeTone> = {
  received: 'outline',
  queued: 'second',
  printing: 'second',
  packed: 'second',
  shipped: 'second',
  delivered: 'accent',
  cancelled: 'muted',
};

const PAYMENT_TONES: Record<PaymentStatus, BadgeTone> = {
  pending: 'outline',
  paid: 'accent',
  refunded: 'muted',
  failed: 'second',
};

const QUOTE_TONES: Record<QuoteStatus, BadgeTone> = {
  new: 'accent',
  quoted: 'second',
  accepted: 'accent',
  declined: 'muted',
  expired: 'muted',
};

export function orderTone(status: OrderStatus): BadgeTone {
  return ORDER_TONES[status] ?? 'outline';
}

export function paymentTone(status: PaymentStatus): BadgeTone {
  return PAYMENT_TONES[status] ?? 'outline';
}

export function quoteTone(status: QuoteStatus): BadgeTone {
  return QUOTE_TONES[status] ?? 'outline';
}

/** 242 → "4h 02m". Print time is stored in minutes. */
export function formatMinutes(minutes: number): string {
  const total = Math.max(0, Math.trunc(minutes));
  const hours = Math.trunc(total / 60);
  const rest = total % 60;
  const padded = rest < 10 ? `0${rest}` : String(rest);
  return hours > 0 ? `${hours}h ${padded}m` : `${rest}m`;
}

/** ISO timestamp → "10 Dec 2026, 14:03". Empty string when unparseable. */
export function formatWhen(iso: string | null | undefined): string {
  if (!iso) return '—';
  const when = new Date(iso);
  if (Number.isNaN(when.getTime())) return '—';
  return when.toLocaleString('en-IN', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

/** ISO date → "16 Dec 2026". */
export function formatDay(iso: string | null | undefined): string {
  if (!iso) return '—';
  const when = new Date(iso);
  if (Number.isNaN(when.getTime())) return '—';
  return when.toLocaleDateString('en-IN', { day: '2-digit', month: 'short', year: 'numeric' });
}

/** Whole days since a timestamp, for the "waiting 3 days" column. */
export function daysSince(iso: string | null | undefined): number | null {
  if (!iso) return null;
  const when = new Date(iso);
  if (Number.isNaN(when.getTime())) return null;
  const ms = Date.now() - when.getTime();
  return Math.max(0, Math.floor(ms / 86_400_000));
}

/** "desk pen cup!" → "desk-pen-cup". Slugs auto-fill but stay editable. */
export function slugify(input: string): string {
  return input
    .toLowerCase()
    .normalize('NFKD')
    .replace(/[^a-z0-9\s-]/g, '')
    .trim()
    .replace(/\s+/g, '-')
    .replace(/-{2,}/g, '-')
    .slice(0, 60);
}
