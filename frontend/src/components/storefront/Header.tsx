import Link from 'next/link';
import { MAIN_NAV, SITE_NAME } from '@/lib/site';
import { CartCount } from './CartCount';

/**
 * The whole navigation chrome: wordmark, four links, cart. No account, no
 * login — buyers never have one.
 *
 * Two rows on a phone, one row from `sm` up.
 *
 * It used to be a single row at every width, and the arithmetic does not
 * work: wordmark + four links + Cart measures 453px, so on a 390px phone the
 * Cart button sat entirely off-screen and the whole document scrolled
 * sideways. Most of this shop's traffic arrives from Instagram, which is to
 * say from phones, so the one control a buyer must be able to reach was the
 * one control they could not.
 *
 * The split puts the wordmark and the cart on the first row, because those
 * two must survive every width, and gives the four section links a row of
 * their own. `overflow-x-auto` on that row is a backstop for a fifth link or
 * a large accessibility font size: it scrolls rather than pushing the cart
 * off the screen again. No drawer and no toggle — a hamburger would hide
 * four short words behind a tap for no gain.
 */
export function Header() {
  return (
    <header className="sticky top-0 z-40 border-b border-line bg-panel/95 backdrop-blur">
      <div className="uts-container flex h-14 items-center justify-between gap-4 sm:h-16">
        <Link
          href="/"
          className="flex shrink-0 items-center gap-2 font-mono text-sm font-bold uppercase tracking-[0.18em] text-bone"
        >
          <span aria-hidden="true" className="uts-layers h-5 w-5 rounded border border-line-2" />
          {SITE_NAME}
        </Link>

        {/* Desktop: the section links sit between wordmark and cart. */}
        <nav aria-label="Main" className="hidden sm:block">
          <ul className="flex items-center gap-2">
            {MAIN_NAV.map((item) => (
              <li key={item.href}>
                <NavLink href={item.href} label={item.label} />
              </li>
            ))}
          </ul>
        </nav>

        <Link
          href="/cart"
          className="inline-flex min-h-tap shrink-0 items-center rounded border border-line-2 px-3 font-mono text-xs uppercase tracking-[0.1em] text-bone transition-colors hover:border-accent hover:text-accent"
        >
          Cart
          <CartCount />
        </Link>
      </div>

      {/*
       * Phone: the same links on their own row. `aria-label` differs from the
       * desktop nav so a screen reader's landmark list does not show two
       * regions with the same name — only one of the two is ever rendered at
       * a given width, but both exist in the DOM.
       */}
      <nav aria-label="Sections" className="border-t border-line sm:hidden">
        <ul className="uts-container flex items-center gap-1 overflow-x-auto py-1">
          {MAIN_NAV.map((item) => (
            <li key={item.href} className="shrink-0">
              <NavLink href={item.href} label={item.label} />
            </li>
          ))}
        </ul>
      </nav>
    </header>
  );
}

function NavLink({ href, label }: { href: string; label: string }) {
  return (
    <Link
      href={href}
      className="inline-flex min-h-tap items-center rounded px-2 font-mono text-xs uppercase tracking-[0.1em] text-muted transition-colors hover:text-bone sm:px-3"
    >
      {label}
    </Link>
  );
}
