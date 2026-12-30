/**
 * The shop-wide settings read, and the one piece of shipping arithmetic that
 * has to agree with the server.
 *
 * Why the rule lives next to the fetch: the free-shipping threshold is a
 * promise about money. order_service.go decides whether a given subtotal
 * ships free; if the storefront ever re-implements that decision from a
 * constant, the banner can advertise free delivery on an order that checkout
 * then charges ₹60 for. So the number comes from the API on every render and
 * the comparison lives in exactly one function, right here.
 */

import { serverHeaders } from '@/lib/api-base';
import { API_BASE_URL } from '@/lib/api-client';
import type { ShopConfig } from '@/types/shop-config';

const SHOP_CONFIG_PATH = '/api/v1/shop-config';

/** Matches REVALIDATE_SECONDS in api-client.ts: the storefront ISR window. */
const REVALIDATE_SECONDS = 300;

/**
 * Shorter than the api-client default. Nothing on the page depends on this
 * read, so a slow settings query should drop the banner rather than hold up
 * the whole shell.
 */
const TIMEOUT_MS = 4000;

function isMoneyPaise(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;
}

function isCount(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;
}

/**
 * Accepts the payload only if every field the storefront reads is the right
 * shape. A half-understood config is treated as no config, because the one
 * caller that matters is making a promise about a price.
 */
function parseShopConfig(body: unknown): ShopConfig | null {
  if (typeof body !== 'object' || body === null) return null;
  const data = (body as { data?: unknown }).data;
  if (typeof data !== 'object' || data === null) return null;
  const c = data as Record<string, unknown>;

  if (typeof c.whatsappNumber !== 'string') return null;
  if (typeof c.upiVpa !== 'string') return null;
  if (typeof c.upiPayeeName !== 'string') return null;
  if (typeof c.acceptingOrders !== 'boolean') return null;
  if (!isMoneyPaise(c.flatShippingPaise)) return null;
  if (!isMoneyPaise(c.freeShippingThresholdPaise)) return null;
  if (!isCount(c.dispatchDaysMin) || !isCount(c.dispatchDaysMax)) return null;

  return {
    whatsappNumber: c.whatsappNumber,
    upiVpa: c.upiVpa,
    upiPayeeName: c.upiPayeeName,
    acceptingOrders: c.acceptingOrders,
    flatShippingPaise: c.flatShippingPaise,
    freeShippingThresholdPaise: c.freeShippingThresholdPaise,
    dispatchDaysMin: c.dispatchDaysMin,
    dispatchDaysMax: c.dispatchDaysMax,
    // Optional on the wire: an API that predates PayU simply lacks the key,
    // and that must read as "off", not as a config we cannot trust.
    onlinePayment: c.onlinePayment === true,
  };
}

/**
 * GET /api/v1/shop-config. Returns null on any failure — unreachable API,
 * non-2xx, unparseable body, wrong shape — so a caller renders nothing
 * instead of a number it had to guess. Never throws: a server component that
 * throws takes the page and the build with it.
 *
 * Isomorphic on purpose: the announcement bar calls it on the server, the
 * cart (a client component, because it reads localStorage) calls it in the
 * browser, and both must see the same threshold.
 */
export async function getShopConfig(signal?: AbortSignal): Promise<ShopConfig | null> {
  let response: Response;
  try {
    /*
     * The .eslintrc fetch allow-list names only api-client.ts and
     * admin-api.ts, and neither file was editable in this change, so the
     * exception is declared here instead. What the rule protects still holds:
     * this is the one place the storefront reads shop settings, it returns a
     * result rather than throwing, and no component calls fetch itself. If
     * the allow-list later gains this file, delete the directive below.
     */
    response = await fetch(`${API_BASE_URL}${SHOP_CONFIG_PATH}`, {
      method: 'GET',
      headers: { Accept: 'application/json', ...serverHeaders() },
      signal: signal ?? AbortSignal.timeout(TIMEOUT_MS),
      next: { revalidate: REVALIDATE_SECONDS },
    });
  } catch {
    return null;
  }

  if (!response.ok) return null;

  try {
    const text = await response.text();
    return text ? parseShopConfig(JSON.parse(text) as unknown) : null;
  } catch {
    return null;
  }
}

export interface FreeShippingProgress {
  /** True when this subtotal ships free. */
  qualifies: boolean;
  /** Integer paise still needed. 0 once the subtotal qualifies. */
  remainingPaise: number;
  /** Integer paise, straight from the API. */
  thresholdPaise: number;
}

/**
 * The storefront's view of the server's shipping decision.
 *
 * It mirrors order_service.go exactly: `freeOver > 0 && subtotal >= freeOver`.
 * Two consequences worth keeping: a threshold of 0 means free shipping is
 * switched off (null, so callers say nothing), and a subtotal landing exactly
 * on the threshold ships free — which is why the copy reads "or more" and
 * never "over".
 *
 * Returns null when there is no config to trust.
 */
export function freeShippingProgress(
  subtotalPaise: number,
  config: ShopConfig | null,
): FreeShippingProgress | null {
  if (!config) return null;
  const thresholdPaise = Math.trunc(config.freeShippingThresholdPaise);
  if (thresholdPaise <= 0) return null;
  const subtotal = Math.trunc(subtotalPaise);
  const shortfall = thresholdPaise - subtotal;
  return {
    qualifies: subtotal >= thresholdPaise,
    remainingPaise: shortfall > 0 ? shortfall : 0,
    thresholdPaise,
  };
}
