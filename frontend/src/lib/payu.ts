/**
 * Hand-off to PayU's payment page.
 *
 * PayU's hosted checkout is entered by POSTing a form to it, so there is no
 * URL to link to: the browser has to submit a real form. The fields come
 * from our server already signed, and are sent exactly as given. Nothing
 * here computes or edits a hash, an amount or a key.
 */

import type { PayUForm } from '@/types';

/** Only ever send the browser to PayU's own hosts. */
const ALLOWED_HOSTS = new Set(['secure.payu.in', 'test.payu.in']);

function isPayUAddress(action: string): boolean {
  try {
    const url = new URL(action);
    return url.protocol === 'https:' && ALLOWED_HOSTS.has(url.hostname);
  } catch {
    return false;
  }
}

/**
 * Submits the signed form to PayU, leaving this page. Returns false (and does
 * nothing) when the address is not PayU's, so a bad response from the API
 * cannot turn this into "post the customer's details to anywhere".
 *
 * The test-mode address is allowed because the same build serves a store that
 * is still on PayU's test account.
 */
export function redirectToPayU(form: PayUForm): boolean {
  if (!isPayUAddress(form.action)) return false;

  const el = document.createElement('form');
  el.method = 'POST';
  el.action = form.action;
  el.style.display = 'none';
  for (const [name, value] of Object.entries(form.fields)) {
    const input = document.createElement('input');
    input.type = 'hidden';
    input.name = name;
    input.value = value;
    el.appendChild(input);
  }
  document.body.appendChild(el);
  el.submit();
  return true;
}

/**
 * The phone an order was placed with is kept for the tab's life so that
 * "pay again" and "check status" do not ask for it twice. It is the same
 * number the customer typed seconds earlier, kept in the same place the
 * order summary already is (sessionStorage), and it goes nowhere else.
 */
const phoneKey = (orderNumber: string) => `uts_phone_${orderNumber}`;

export function rememberPhone(orderNumber: string, phone: string): void {
  try {
    sessionStorage.setItem(phoneKey(orderNumber), phone);
  } catch {
    /* storage may be blocked; the order page then asks for the phone */
  }
}

export function recallPhone(orderNumber: string): string {
  try {
    return sessionStorage.getItem(phoneKey(orderNumber)) ?? '';
  } catch {
    return '';
  }
}
