/**
 * /admin/orders/new — an order the owner enters by hand.
 *
 * `?relatedTo=<orderId>` starts it as a return or replacement for that order.
 * useSearchParams needs a Suspense boundary to prerender, so the form sits
 * inside one.
 */

'use client';

import { Suspense } from 'react';
import { useSearchParams } from 'next/navigation';
import { LoadingRows, ManualOrderForm } from '@/components/admin';

function NewOrder() {
  const relatedTo = useSearchParams().get('relatedTo') ?? undefined;
  // Keyed so that opening the form for another order starts clean.
  return <ManualOrderForm key={relatedTo ?? 'new'} relatedTo={relatedTo} />;
}

export default function NewOrderPage() {
  return (
    <Suspense fallback={<LoadingRows rows={6} />}>
      <NewOrder />
    </Suspense>
  );
}
