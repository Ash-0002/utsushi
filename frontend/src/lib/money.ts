/**
 * Money is integer paise everywhere in this app. ₹499 is 49900.
 * This file is the only place that turns paise into something a person reads,
 * and it never touches a float: no toFixed, no division that keeps a remainder.
 */

const RUPEE = '₹';

/** Groups the rupee part the Indian way: 1234567 → "12,34,567". */
function groupIndian(rupees: number): string {
  const digits = String(rupees);
  if (digits.length <= 3) return digits;
  const last3 = digits.slice(-3);
  const rest = digits.slice(0, -3);
  const grouped = rest.replace(/\B(?=(\d{2})+(?!\d))/g, ',');
  return `${grouped},${last3}`;
}

/**
 * 49900 → "₹499". 49950 → "₹499.50".
 * Paise are shown only when they are not zero, because a catalogue of whole
 * rupees should not be littered with ".00".
 */
export function formatPaise(paise: number): string {
  const n = Math.trunc(paise);
  const sign = n < 0 ? '-' : '';
  const abs = Math.abs(n);
  const rupees = Math.trunc(abs / 100);
  const remainder = abs % 100;
  const body = groupIndian(rupees);
  if (remainder === 0) return `${sign}${RUPEE}${body}`;
  const pad = remainder < 10 ? `0${remainder}` : String(remainder);
  return `${sign}${RUPEE}${body}.${pad}`;
}

/** Unit price of a variant: base price plus the variant's delta. */
export function unitPaise(pricePaise: number, priceDeltaPaise = 0): number {
  return Math.trunc(pricePaise) + Math.trunc(priceDeltaPaise);
}

/** Integer line total. Quantity is clamped to a sane 1–50 per API_FLOW.md. */
export function linePaise(unit: number, quantity: number): number {
  return Math.trunc(unit) * Math.trunc(quantity);
}

export function sumPaise(values: readonly number[]): number {
  return values.reduce((total, v) => total + Math.trunc(v), 0);
}

/**
 * Percent off for a listing badge: round((compareAt - price) / compareAt * 100).
 * Null unless compareAt is above price and the result is at least 1.
 */
export function percentOff(pricePaise: number, compareAtPaise: number | null | undefined): number | null {
  if (!compareAtPaise || compareAtPaise <= pricePaise) return null;
  const pct = Math.round(((compareAtPaise - pricePaise) / compareAtPaise) * 100);
  return pct >= 1 ? pct : null;
}
