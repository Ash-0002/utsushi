import { Suspense } from 'react';
import { AdminLoginForm } from '@/components/admin';
import { Skeleton } from '@/components/ui';

export const metadata = {
  title: 'Sign in · Admin',
  robots: { index: false, follow: false },
};

/**
 * A server shell around the client form. The form reads ?next= with
 * useSearchParams, which needs a Suspense boundary to prerender.
 */
export default function AdminLoginPage() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center px-4 py-12">
      <div className="mb-8">
        <span className="font-mono text-sm font-bold uppercase tracking-[0.18em] text-accent">
          Utsushi
        </span>
        <h1 className="mt-2 font-mono text-xl font-bold uppercase tracking-[0.12em] text-bone">
          Admin sign in
        </h1>
        <p className="mt-2 text-sm text-muted">
          The shop floor, the print queue and the money. Owner accounts only.
        </p>
      </div>

      <Suspense
        fallback={
          <div className="flex flex-col gap-5">
            <Skeleton className="h-16 w-full" label="Loading the sign-in form" />
            <Skeleton className="h-16 w-full" />
            <Skeleton className="h-14 w-full" />
          </div>
        }
      >
        <AdminLoginForm />
      </Suspense>
    </main>
  );
}
