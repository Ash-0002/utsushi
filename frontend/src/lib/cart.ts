/**
 * The cart lives in localStorage and holds ids and quantities only — never a
 * price. Display prices are re-read from the API on mount, and the only total
 * that counts is the one POST /orders sends back.
 */

import type { Cart, CartLine } from '@/types';

export const CART_KEY = 'uts_cart_v1';
export const CART_EVENT = 'uts:cart';

/** A cart older than this is somebody else's week. Discard it on read. */
const MAX_AGE_MS = 30 * 24 * 60 * 60 * 1000;

/** POST /orders accepts 1–20 lines, 1–50 of each. */
export const MAX_LINES = 20;
export const MAX_QUANTITY = 50;

export const EMPTY_CART: Cart = { v: 1, lines: [], updatedAt: 0 };

export type CartAction =
  | { type: 'add'; productId: string; variantId: string; quantity?: number }
  | { type: 'setQuantity'; productId: string; variantId: string; quantity: number }
  | { type: 'remove'; productId: string; variantId: string }
  | { type: 'clear' };

function clampQuantity(quantity: number): number {
  const n = Math.trunc(quantity);
  if (!Number.isFinite(n) || n < 1) return 1;
  return Math.min(n, MAX_QUANTITY);
}

function isLine(value: unknown): value is CartLine {
  if (typeof value !== 'object' || value === null) return false;
  const line = value as Partial<CartLine>;
  return (
    typeof line.productId === 'string' &&
    line.productId.length > 0 &&
    typeof line.variantId === 'string' &&
    line.variantId.length > 0 &&
    typeof line.quantity === 'number' &&
    Number.isFinite(line.quantity)
  );
}

/** Anything that is not exactly our shape is thrown away, not repaired. */
export function parseCart(raw: string | null, now: number = Date.now()): Cart {
  if (!raw) return EMPTY_CART;
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw) as unknown;
  } catch {
    return EMPTY_CART;
  }
  if (typeof parsed !== 'object' || parsed === null) return EMPTY_CART;
  const candidate = parsed as Partial<Cart>;
  if (candidate.v !== 1 || !Array.isArray(candidate.lines)) return EMPTY_CART;
  const updatedAt = typeof candidate.updatedAt === 'number' ? candidate.updatedAt : 0;
  if (updatedAt > 0 && now - updatedAt > MAX_AGE_MS) return EMPTY_CART;

  const lines = candidate.lines
    .filter(isLine)
    .map((line) => ({
      productId: line.productId,
      variantId: line.variantId,
      quantity: clampQuantity(line.quantity),
    }))
    .slice(0, MAX_LINES);

  return { v: 1, lines, updatedAt };
}

/** Pure. Given a cart and an action, the next cart. */
export function cartReducer(cart: Cart, action: CartAction, now: number = Date.now()): Cart {
  switch (action.type) {
    case 'add': {
      const quantity = clampQuantity(action.quantity ?? 1);
      const index = cart.lines.findIndex(
        (l) => l.productId === action.productId && l.variantId === action.variantId,
      );
      if (index >= 0) {
        const existing = cart.lines[index];
        if (!existing) return cart;
        const lines = [...cart.lines];
        lines[index] = { ...existing, quantity: clampQuantity(existing.quantity + quantity) };
        return { v: 1, lines, updatedAt: now };
      }
      if (cart.lines.length >= MAX_LINES) return cart;
      return {
        v: 1,
        lines: [
          ...cart.lines,
          { productId: action.productId, variantId: action.variantId, quantity },
        ],
        updatedAt: now,
      };
    }
    case 'setQuantity': {
      if (Math.trunc(action.quantity) < 1) {
        return cartReducer(cart, { type: 'remove', productId: action.productId, variantId: action.variantId }, now);
      }
      const quantity = clampQuantity(action.quantity);
      let changed = false;
      const lines = cart.lines.map((line) => {
        if (line.productId !== action.productId || line.variantId !== action.variantId) return line;
        changed = true;
        return { ...line, quantity };
      });
      return changed ? { v: 1, lines, updatedAt: now } : cart;
    }
    case 'remove': {
      const lines = cart.lines.filter(
        (l) => !(l.productId === action.productId && l.variantId === action.variantId),
      );
      return lines.length === cart.lines.length ? cart : { v: 1, lines, updatedAt: now };
    }
    case 'clear':
      return cart.lines.length === 0 ? cart : { v: 1, lines: [], updatedAt: now };
  }
}

export function cartCount(cart: Cart): number {
  return cart.lines.reduce((total, line) => total + line.quantity, 0);
}

export function findLine(cart: Cart, productId: string, variantId: string): CartLine | undefined {
  return cart.lines.find((l) => l.productId === productId && l.variantId === variantId);
}

/* --------------------------------------------------------------- storage */

function storage(): Storage | null {
  if (typeof window === 'undefined') return null;
  try {
    return window.localStorage;
  } catch {
    // Private-mode Safari and locked-down WebViews throw on access.
    return null;
  }
}

export function readCart(): Cart {
  const store = storage();
  if (!store) return EMPTY_CART;
  try {
    return parseCart(store.getItem(CART_KEY));
  } catch {
    return EMPTY_CART;
  }
}

export function writeCart(cart: Cart): void {
  const store = storage();
  if (!store) return;
  try {
    store.setItem(CART_KEY, JSON.stringify(cart));
  } catch {
    // Out of quota: the in-memory cart still works for this page view.
  }
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new CustomEvent<Cart>(CART_EVENT, { detail: cart }));
  }
}

/** Read, reduce, write, notify. Returns the cart that was written. */
export function dispatchCart(action: CartAction): Cart {
  const next = cartReducer(readCart(), action);
  writeCart(next);
  return next;
}

/** Same-tab writes arrive as CART_EVENT, other tabs as `storage`. */
export function subscribeCart(listener: (cart: Cart) => void): () => void {
  if (typeof window === 'undefined') return () => undefined;
  const onLocal = (event: Event) => {
    const detail = (event as CustomEvent<Cart>).detail;
    listener(detail ?? readCart());
  };
  const onStorage = (event: StorageEvent) => {
    if (event.key !== null && event.key !== CART_KEY) return;
    listener(readCart());
  };
  window.addEventListener(CART_EVENT, onLocal);
  window.addEventListener('storage', onStorage);
  return () => {
    window.removeEventListener(CART_EVENT, onLocal);
    window.removeEventListener('storage', onStorage);
  };
}
