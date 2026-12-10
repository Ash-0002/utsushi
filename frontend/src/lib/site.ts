/** Shop-wide constants. There is no buyer account anywhere in this storefront. */

export const SITE_NAME = 'Utsushi';
export const SITE_TAGLINE = 'Made-to-order 3D printed objects, printed in Noida.';

export const SITE_URL = process.env.NEXT_PUBLIC_SITE_URL || 'http://localhost:3000';

/** Digits only, e.g. 919876543210. Empty until the shop number is set. */
const WHATSAPP_NUMBER = (process.env.NEXT_PUBLIC_WHATSAPP || '').replace(/\D/g, '');

/** null when no number is configured, so callers render nothing rather than a dead link. */
export function whatsappLink(message?: string): string | null {
  if (!WHATSAPP_NUMBER) return null;
  const base = `https://wa.me/${WHATSAPP_NUMBER}`;
  return message ? `${base}?text=${encodeURIComponent(message)}` : base;
}

export const MAIN_NAV = [
  { href: '/shop', label: 'Shop' },
  { href: '/custom', label: 'Custom' },
  { href: '/studio', label: 'Studio' },
  { href: '/track', label: 'Track' },
] as const;
