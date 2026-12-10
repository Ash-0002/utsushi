import Link from 'next/link';
import { MAIN_NAV, SITE_NAME } from '@/lib/site';
import { CartCount } from './CartCount';

/**
 * The whole navigation chrome: wordmark, four links, cart. No account, no
 * login — buyers never have one.
 */
export function Header() {
  return (
    <header className="sticky top-0 z-40 border-b border-line bg-panel/95 backdrop-blur">
      <div className="uts-container flex h-16 items-center justify-between gap-4">
        <Link
          href="/"
          className="flex items-center gap-2 font-mono text-sm font-bold uppercase tracking-[0.18em] text-bone"
        >
          <span aria-hidden="true" className="uts-layers h-5 w-5 rounded border border-line-2" />
          {SITE_NAME}
        </Link>

        <nav aria-label="Main" className="flex items-center">
          <ul className="flex items-center gap-1 sm:gap-2">
            {MAIN_NAV.map((item) => (
              <li key={item.href}>
                <Link
                  href={item.href}
                  className="inline-flex min-h-tap items-center rounded px-2 font-mono text-xs uppercase tracking-[0.1em] text-muted transition-colors hover:text-bone sm:px-3"
                >
                  {item.label}
                </Link>
              </li>
            ))}
            <li>
              <Link
                href="/cart"
                className="inline-flex min-h-tap items-center rounded border border-line-2 px-3 font-mono text-xs uppercase tracking-[0.1em] text-bone transition-colors hover:border-accent hover:text-accent"
              >
                Cart
                <CartCount />
              </Link>
            </li>
          </ul>
        </nav>
      </div>
    </header>
  );
}
