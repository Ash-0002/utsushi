/**
 * Field rules mirrored from backend/internal/validator. These two must agree:
 * the server is authoritative, this exists so a buyer sees the problem before
 * a round trip.
 */

const PINCODE = /^[1-9][0-9]{5}$/;
const DIGITS_10_15 = /^[0-9]{10,15}$/;

/** Strips what Indian customers actually type: "+91 98765 43210", "098765-43210". */
export function normalisePhone(raw: string): string {
  const digits = raw.replace(/\D/g, '');
  if (digits.length === 12 && digits.startsWith('91')) return digits.slice(2);
  if (digits.length === 11 && digits.startsWith('0')) return digits.slice(1);
  return digits;
}

export function isPhone(normalised: string): boolean {
  return DIGITS_10_15.test(normalised);
}

export function isPincode(value: string): boolean {
  return PINCODE.test(value.trim());
}

export function inRange(value: string, min: number, max: number): boolean {
  const n = [...value.trim()].length;
  return n >= min && n <= max;
}

export interface CheckoutFields {
  name: string;
  phone: string;
  email: string;
  addressLine1: string;
  addressLine2: string;
  city: string;
  state: string;
  pincode: string;
  note: string;
}

export type FieldErrors = Partial<Record<keyof CheckoutFields | 'items', string>>;

/** Same messages the server returns, so the two never contradict each other. */
export function validateCheckout(f: CheckoutFields): FieldErrors {
  const errors: FieldErrors = {};

  if (!inRange(f.name, 2, 80)) errors.name = 'Enter your full name.';

  if (!isPhone(normalisePhone(f.phone))) {
    errors.phone = 'Enter a 10-digit mobile number we can reach on WhatsApp.';
  }
  if (!inRange(f.addressLine1, 5, 160)) errors.addressLine1 = 'Enter the street address.';
  if (!inRange(f.city, 2, 60)) errors.city = 'Enter the city.';
  if (!inRange(f.state, 2, 60)) errors.state = 'Enter the state.';
  if (!isPincode(f.pincode)) errors.pincode = 'Enter a 6-digit pincode.';

  const email = f.email.trim();
  if (email && (!email.includes('@') || !inRange(email, 5, 120))) {
    errors.email = 'That email address does not look right.';
  }
  return errors;
}
