/**
 * The admin shell: the auth gate plus the sidebar.
 *
 * GET /admin/auth/me runs once on mount. A 401 (after the client's one silent
 * refresh) means the session is gone, so the shell routes to the login page
 * carrying ?next=. A network error means the API is down, which is a different
 * thing entirely — that shows a retry, because bouncing an operator to a login
 * form they also cannot submit is a dead end.
 *
 * Nothing here reads a cookie. uts_at and uts_rt are httpOnly; the only honest
 * signal is the status code.
 */

'use client';

import Link from 'next/link';
import { usePathname, useRouter } from 'next/navigation';
import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { Badge, Button, Skeleton } from '@/components/ui';
import { cn } from '@/lib/cn';
import { getDashboard, getMe, logout } from '@/lib/admin-api';
import type { AdminUser } from '@/types/admin';
import type { ApiErrorBody } from '@/types';
import { ErrorPanel } from './Chrome';

interface NavItem {
  href: string;
  label: string;
  /** Two mono characters, shown when the sidebar is collapsed to icons. */
  glyph: string;
  badge?: number;
}

const NAV: readonly Omit<NavItem, 'badge'>[] = [
  { href: '/admin', label: 'Dashboard', glyph: 'DB' },
  { href: '/admin/orders', label: 'Orders', glyph: 'OR' },
  { href: '/admin/products', label: 'Products', glyph: 'PR' },
  { href: '/admin/categories', label: 'Categories', glyph: 'CT' },
  { href: '/admin/promos', label: 'Promo codes', glyph: 'PC' },
  { href: '/admin/instagram', label: 'Instagram', glyph: 'IG' },
  { href: '/admin/quotes', label: 'Quotes', glyph: 'QT' },
  { href: '/admin/settings', label: 'Settings', glyph: 'ST' },
];

function isActive(pathname: string, href: string): boolean {
  if (href === '/admin') return pathname === '/admin';
  return pathname === href || pathname.startsWith(`${href}/`);
}

export function AdminShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();

  const [user, setUser] = useState<AdminUser | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [checking, setChecking] = useState(true);
  const [attempt, setAttempt] = useState(0);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [receivedCount, setReceivedCount] = useState(0);
  const [newQuotes, setNewQuotes] = useState(0);

  useEffect(() => {
    let cancelled = false;
    setChecking(true);
    setError(null);
    void (async () => {
      const result = await getMe();
      if (cancelled) return;
      if (result.ok) {
        setUser(result.data);
        setChecking(false);
        return;
      }
      setChecking(false);
      const loggedOut =
        result.loggedOut === true ||
        result.error.code === 'UNAUTHENTICATED' ||
        result.error.code === 'FORBIDDEN';
      if (loggedOut) {
        const next = pathname && pathname.startsWith('/admin') ? pathname : '/admin';
        router.replace(`/admin/login?next=${encodeURIComponent(next)}`);
        return;
      }
      setError(result.error);
    })();
    return () => {
      cancelled = true;
    };
    // pathname is deliberately out of the deps: the gate runs once per mount,
    // not on every navigation inside the shell.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [router, attempt]);

  /* Sidebar badges. Shares the dashboard aggregate rather than inventing a
   * counts endpoint; a failure here leaves the badges at zero and is silent,
   * because a missing badge must never block the shell. */
  useEffect(() => {
    if (!user) return;
    let cancelled = false;
    void (async () => {
      const result = await getDashboard();
      if (cancelled || !result.ok) return;
      setReceivedCount(result.data.ordersByStatus?.received ?? 0);
      setNewQuotes(result.data.newQuoteCount ?? 0);
    })();
    return () => {
      cancelled = true;
    };
  }, [user, pathname]);

  // The drawer is a route-local thing: navigating closes it.
  useEffect(() => {
    setDrawerOpen(false);
  }, [pathname]);

  useEffect(() => {
    if (!drawerOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setDrawerOpen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [drawerOpen]);

  const onLogout = useCallback(async () => {
    await logout();
    router.replace('/admin/login');
  }, [router]);

  const items: NavItem[] = NAV.map((item) => {
    if (item.href === '/admin/orders' && receivedCount > 0) return { ...item, badge: receivedCount };
    if (item.href === '/admin/quotes' && newQuotes > 0) return { ...item, badge: newQuotes };
    return { ...item };
  });

  if (checking) {
    return (
      <div className="min-h-dvh bg-void p-4 sm:p-6">
        <Skeleton className="h-8 w-40" label="Checking your session" />
        <div className="mt-6 grid gap-4 lg:grid-cols-[15rem_1fr]">
          <Skeleton className="hidden h-96 w-full rounded-lg lg:block" />
          <Skeleton className="h-96 w-full rounded-lg" />
        </div>
      </div>
    );
  }

  if (error) {
    return (
      <div className="mx-auto min-h-dvh max-w-xl bg-void p-4 sm:p-8">
        <h1 className="mb-4 font-mono text-lg font-bold uppercase tracking-[0.12em]">
          Utsushi admin
        </h1>
        <ErrorPanel error={error} what="check your session" onRetry={() => setAttempt((n) => n + 1)} />
        <p className="mt-4 text-sm text-muted">
          The API is not answering. Nothing is lost — try again once it is back.
        </p>
      </div>
    );
  }

  if (!user) {
    // The redirect to /admin/login is already in flight.
    return (
      <div className="min-h-dvh bg-void p-6">
        <Skeleton className="h-8 w-48" label="Redirecting to sign in" />
      </div>
    );
  }

  return (
    <div className="min-h-dvh bg-void">
      <a
        href="#admin-main"
        className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50 focus:rounded focus:bg-accent focus:px-4 focus:py-2 focus:font-mono focus:text-xs focus:uppercase focus:text-accent-ink"
      >
        Skip to content
      </a>

      {/* Mobile bar: under 640px the sidebar is a drawer behind this button. */}
      <div className="flex items-center justify-between gap-3 border-b border-line bg-panel px-4 py-3 sm:hidden">
        <Button
          variant="ghost"
          aria-expanded={drawerOpen}
          aria-controls="admin-nav"
          onClick={() => setDrawerOpen((open) => !open)}
        >
          Menu
        </Button>
        <span className="font-mono text-xs font-bold uppercase tracking-[0.14em] text-accent">
          Utsushi
        </span>
      </div>

      <div className="sm:flex">
        {drawerOpen ? (
          <button
            type="button"
            aria-label="Close navigation"
            className="fixed inset-0 z-30 bg-void/80 sm:hidden"
            onClick={() => setDrawerOpen(false)}
          />
        ) : null}

        <nav
          id="admin-nav"
          aria-label="Admin sections"
          className={cn(
            'z-40 border-line bg-panel sm:sticky sm:top-0 sm:block sm:h-dvh sm:w-16 sm:border-r lg:w-60',
            drawerOpen
              ? 'fixed inset-y-0 left-0 block w-64 border-r'
              : 'hidden',
          )}
        >
          <div className="hidden px-4 py-5 lg:block">
            <span className="font-mono text-sm font-bold uppercase tracking-[0.18em] text-accent">
              Utsushi
            </span>
            <span className="mt-1 block font-mono text-2xs uppercase tracking-[0.12em] text-dim">
              Admin
            </span>
          </div>

          <ul className="flex flex-col gap-1 p-2">
            {items.map((item) => {
              const active = isActive(pathname ?? '', item.href);
              return (
                <li key={item.href}>
                  <Link
                    href={item.href}
                    aria-current={active ? 'page' : undefined}
                    className={cn(
                      'flex min-h-tap items-center gap-3 rounded px-3 font-mono text-xs uppercase tracking-[0.1em] transition-colors',
                      active
                        ? 'bg-panel-2 text-accent'
                        : 'text-muted hover:bg-panel-2 hover:text-bone',
                    )}
                  >
                    <span aria-hidden="true" className="w-6 shrink-0 text-2xs font-bold">
                      {item.glyph}
                    </span>
                    <span className={cn('flex-1', !drawerOpen && 'sr-only lg:not-sr-only')}>
                      {item.label}
                    </span>
                    {item.badge ? (
                      <Badge tone="accent" className={cn(!drawerOpen && 'hidden lg:inline-flex')}>
                        {item.badge}
                      </Badge>
                    ) : null}
                  </Link>
                </li>
              );
            })}
          </ul>

          <div className="border-t border-line p-3">
            <p
              className={cn(
                'mb-2 truncate font-mono text-2xs uppercase text-dim',
                !drawerOpen && 'hidden lg:block',
              )}
              title={user.email}
            >
              {user.name || user.email}
            </p>
            <Button variant="quiet" onClick={() => void onLogout()}>
              <span aria-hidden="true" className="lg:hidden">
                ⏏
              </span>
              <span className={cn(!drawerOpen && 'sr-only lg:not-sr-only')}>Sign out</span>
            </Button>
          </div>
        </nav>

        <main id="admin-main" className="min-w-0 flex-1 p-4 sm:p-6 lg:p-8">
          {children}
        </main>
      </div>
    </div>
  );
}
