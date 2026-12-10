import Link from 'next/link';
import { buttonClasses } from '@/components/ui';

export default function NotFound() {
  return (
    <div className="uts-container flex min-h-dvh flex-col items-center justify-center text-center">
      <p className="font-mono text-2xs uppercase tracking-[0.2em] text-dim">404</p>
      <h1 className="mt-4 text-3xl font-bold text-bone">That page is not on the printer</h1>
      <p className="mt-3 max-w-[44ch] text-sm text-muted">
        The object may have been withdrawn, or the link may be mistyped.
      </p>
      <Link href="/shop" className={`${buttonClasses('primary')} mt-8`}>
        Browse the shop
      </Link>
    </div>
  );
}
