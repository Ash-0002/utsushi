import Link from 'next/link';
import { SITE_NAME, SITE_TAGLINE, whatsappLink } from '@/lib/site';

const SHOP_LINKS = [
  { href: '/shop', label: 'All objects' },
  { href: '/custom', label: 'Send a file' },
  { href: '/track', label: 'Track an order' },
  { href: '/studio', label: 'The studio' },
] as const;

const POLICY_LINKS = [
  { href: '/policies/shipping', label: 'Shipping' },
  { href: '/policies/returns', label: 'Returns' },
  { href: '/policies/privacy', label: 'Privacy' },
  { href: '/policies/terms', label: 'Terms' },
] as const;

export function Footer() {
  const wa = whatsappLink('Hi, I have a question about an Utsushi print.');

  return (
    <footer className="mt-auto border-t border-line bg-band">
      <div className="uts-container grid gap-10 py-12 sm:grid-cols-2 lg:grid-cols-4">
        <div>
          <p className="font-mono text-sm font-bold uppercase tracking-[0.18em] text-bone">
            {SITE_NAME}
          </p>
          <p className="mt-3 max-w-[34ch] text-sm text-muted">{SITE_TAGLINE}</p>
        </div>

        <nav aria-label="Shop">
          <h2 className="font-mono text-2xs font-bold uppercase text-dim">Shop</h2>
          <ul className="mt-3 space-y-2">
            {SHOP_LINKS.map((link) => (
              <li key={link.href}>
                <Link href={link.href} className="text-sm text-muted hover:text-bone">
                  {link.label}
                </Link>
              </li>
            ))}
          </ul>
        </nav>

        <nav aria-label="Policies">
          <h2 className="font-mono text-2xs font-bold uppercase text-dim">Policies</h2>
          <ul className="mt-3 space-y-2">
            {POLICY_LINKS.map((link) => (
              <li key={link.href}>
                <Link href={link.href} className="text-sm text-muted hover:text-bone">
                  {link.label}
                </Link>
              </li>
            ))}
          </ul>
        </nav>

        <div>
          <h2 className="font-mono text-2xs font-bold uppercase text-dim">Talk to us</h2>
          <p className="mt-3 text-sm text-muted">
            Noida, Uttar Pradesh. Printing runs Monday to Saturday.
          </p>
          {wa ? (
            <a
              href={wa}
              rel="noopener noreferrer"
              className="mt-3 inline-flex min-h-tap items-center font-mono text-xs uppercase tracking-[0.1em] text-accent hover:underline"
            >
              WhatsApp
            </a>
          ) : null}
        </div>
      </div>

      <div className="border-t border-line">
        <div className="uts-container flex flex-wrap items-center justify-between gap-2 py-5">
          <p className="font-mono text-2xs uppercase text-dim">
            {SITE_NAME} · Nothing held in stock
          </p>
          <p className="font-mono text-2xs uppercase text-dim">Prices in INR</p>
        </div>
      </div>
    </footer>
  );
}
