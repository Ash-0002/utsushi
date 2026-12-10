/**
 * /admin/products/new — one POST, which creates product, variants and media in
 * a single transaction server-side.
 */

'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useCallback } from 'react';
import { buttonClasses } from '@/components/ui';
import { createProduct } from '@/lib/admin-api';
import { PageHeader, ProductForm } from '@/components/admin';
import type { ProductWrite } from '@/types/admin';

export default function NewProductPage() {
  const router = useRouter();

  const onSubmit = useCallback(
    async (body: ProductWrite) => {
      const result = await createProduct(body);
      if (result.ok) {
        router.push(`/admin/products/${result.data.id}`);
        return { ok: true };
      }
      return { ok: false, error: result.error };
    },
    [router],
  );

  return (
    <>
      <PageHeader
        title="New product"
        subtitle="It starts as a draft. The storefront never shows a draft."
        actions={
          <Link href="/admin/products" className={buttonClasses('quiet', 'md')}>
            Back to catalogue
          </Link>
        }
      />
      <ProductForm submitLabel="Create product" onSubmit={onSubmit} />
    </>
  );
}
