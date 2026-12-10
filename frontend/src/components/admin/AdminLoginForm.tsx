/**
 * Admin sign-in.
 *
 * The server sets uts_at and uts_rt as httpOnly cookies, so there is nothing
 * for this component to store. It posts, and on success it navigates.
 *
 * The 401 message is shown exactly as the server wrote it. The API returns the
 * same message and the same timing for an unknown email and a wrong password,
 * and this form must not undo that by guessing at a friendlier wording.
 */

'use client';

import { useRouter, useSearchParams } from 'next/navigation';
import { useCallback, useEffect, useState } from 'react';
import { Button, Input } from '@/components/ui';
import { login } from '@/lib/admin-api';
import type { ApiErrorBody } from '@/types';
import { Notice } from './Chrome';

/**
 * Only a path inside the admin panel is followed. `?next=https://elsewhere`,
 * `?next=//elsewhere` and `?next=/` are all discarded: an open redirect on a
 * login form is how a phishing page borrows a real domain.
 */
export function safeNext(raw: string | null): string {
  if (!raw) return '/admin';
  if (!raw.startsWith('/admin')) return '/admin';
  if (raw.startsWith('//') || raw.includes('\\')) return '/admin';
  // /adminsomething is not /admin or /admin/...
  if (raw.length > 6 && raw[6] !== '/' && raw[6] !== '?') return '/admin';
  return raw;
}

export function AdminLoginForm() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const next = safeNext(searchParams.get('next'));

  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [submitting, setSubmitting] = useState(false);
  const [cooldown, setCooldown] = useState(0);

  // 429 carries Retry-After. The button stays disabled until it runs out,
  // because hammering a rate limiter only extends it.
  useEffect(() => {
    if (cooldown <= 0) return;
    const timer = window.setTimeout(() => setCooldown((n) => n - 1), 1000);
    return () => window.clearTimeout(timer);
  }, [cooldown]);

  const onSubmit = useCallback(
    async (e: React.FormEvent) => {
      e.preventDefault();
      if (submitting || cooldown > 0) return;

      const found: Record<string, string> = {};
      if (!email.trim()) found.email = 'Enter your email.';
      if (!password) found.password = 'Enter your password.';
      setFieldErrors(found);
      if (Object.keys(found).length > 0) return;

      setError(null);
      setSubmitting(true);
      const result = await login({ email: email.trim(), password });
      setSubmitting(false);

      if (result.ok) {
        setPassword('');
        router.replace(next);
        return;
      }

      if (result.error.fields) setFieldErrors(result.error.fields);
      if (result.retryAfterSeconds !== undefined) setCooldown(result.retryAfterSeconds);
      setError(result.error);
    },
    [cooldown, email, next, password, router, submitting],
  );

  return (
    <form onSubmit={onSubmit} noValidate className="flex flex-col gap-5">
      {error ? (
        <Notice tone="bad">
          {error.code === 'RATE_LIMITED' && cooldown > 0
            ? `${error.message} Try again in ${cooldown}s.`
            : error.message}
        </Notice>
      ) : null}

      <Input
        id="admin-email"
        label="Email"
        type="email"
        name="email"
        autoComplete="username"
        value={email}
        error={fieldErrors.email}
        onChange={(e) => setEmail(e.target.value)}
      />

      <Input
        id="admin-password"
        label="Password"
        type="password"
        name="password"
        autoComplete="current-password"
        value={password}
        error={fieldErrors.password}
        onChange={(e) => setPassword(e.target.value)}
      />

      <Button type="submit" variant="primary" size="lg" block disabled={submitting || cooldown > 0}>
        {submitting ? 'Signing in…' : cooldown > 0 ? `Wait ${cooldown}s` : 'Sign in'}
      </Button>

      <p className="font-mono text-2xs uppercase tracking-[0.1em] text-dim">
        Sessions last 15 minutes and renew silently for 30 days.
      </p>
    </form>
  );
}
