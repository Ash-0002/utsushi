/**
 * The admin segment's layout.
 *
 * /admin/login must render outside the auth gate, or an operator whose session
 * expired would be redirected to a page that redirects them again. The gate is
 * therefore applied by pathname rather than by nesting.
 */

'use client';

import { usePathname } from 'next/navigation';
import { AdminShell } from '@/components/admin';

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  const pathname = usePathname() ?? '';

  if (pathname === '/admin/login' || pathname.startsWith('/admin/login/')) {
    return <div className="min-h-dvh bg-void">{children}</div>;
  }

  return <AdminShell>{children}</AdminShell>;
}
