/**
 * /admin/products/[id] — edit, soft delete, restore.
 *
 * DELETE sets deleted_at and never removes a row an order points at, so the
 * confirmation says "hide", not "destroy": nothing is actually lost.
 */

'use client';

import Link from 'next/link';
import { useParams } from 'next/navigation';
import { useCallback, useEffect, useState } from 'react';
import { Badge, buttonClasses } from '@/components/ui';
import { deleteProduct, getProduct, restoreProduct, updateProduct } from '@/lib/admin-api';
import {
  ConfirmButton,
  ErrorPanel,
  LoadingRows,
  Notice,
  PageHeader,
  ProductForm,
} from '@/components/admin';
import type { AdminProduct, ProductWrite } from '@/types/admin';
import type { ApiErrorBody } from '@/types';

export default function EditProductPage() {
  const params = useParams<{ id: string }>();
  const id = typeof params?.id === 'string' ? params.id : '';

  const [product, setProduct] = useState<AdminProduct | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [actionError, setActionError] = useState<ApiErrorBody | null>(null);
  const [actionDone, setActionDone] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);
  const [busy, setBusy] = useState(false);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  useEffect(() => {
    if (!id) return;
    let cancelled = false;
    setLoading(true);
    setError(null);
    void (async () => {
      const result = await getProduct(id);
      if (cancelled) return;
      setLoading(false);
      if (result.ok) setProduct(result.data);
      else setError(result.error);
    })();
    return () => {
      cancelled = true;
    };
  }, [id, attempt]);

  const onSubmit = useCallback(
    async (body: ProductWrite) => {
      const result = await updateProduct(id, body);
      if (result.ok) {
        setProduct(result.data);
        return { ok: true };
      }
      return { ok: false, error: result.error };
    },
    [id],
  );

  const onDelete = useCallback(async () => {
    setBusy(true);
    setActionError(null);
    setActionDone(null);
    const result = await deleteProduct(id);
    setBusy(false);
    if (result.ok) {
      setActionDone('Hidden. Orders that reference it are untouched.');
      setAttempt((n) => n + 1);
      return;
    }
    setActionError(result.error);
  }, [id]);

  const onRestore = useCallback(async () => {
    setBusy(true);
    setActionError(null);
    setActionDone(null);
    const result = await restoreProduct(id);
    setBusy(false);
    if (result.ok) {
      setProduct(result.data);
      setActionDone('Restored.');
      return;
    }
    setActionError(result.error);
  }, [id]);

  return (
    <>
      <PageHeader
        title={product ? product.name : 'Product'}
        subtitle={product ? product.slug : undefined}
        actions={
          <Link href="/admin/products" className={buttonClasses('quiet', 'md')}>
            Back to catalogue
          </Link>
        }
      />

      {loading ? (
        <LoadingRows rows={8} />
      ) : error ? (
        <ErrorPanel error={error} what="load this product" onRetry={retry} />
      ) : !product ? (
        <ErrorPanel
          error={{ code: 'NOT_FOUND', message: 'This product does not exist.' }}
          what="load this product"
        />
      ) : (
        <div className="flex flex-col gap-4">
          {product.deletedAt ? (
            <Notice tone="warn">
              <span className="mr-2">
                <Badge tone="muted">deleted</Badge>
              </span>
              Soft-deleted. It is off the storefront but still attached to past orders.
            </Notice>
          ) : null}
          {actionError ? (
            <Notice tone="bad">
              {actionError.code === 'CONFLICT'
                ? `${actionError.message} The slug was taken while this was hidden — change it first.`
                : actionError.message}
            </Notice>
          ) : null}
          {actionDone ? <Notice tone="ok">{actionDone}</Notice> : null}

          <ProductForm
            key={product.id}
            product={product}
            submitLabel="Save changes"
            onSubmit={onSubmit}
            extraActions={
              product.deletedAt ? (
                <ConfirmButton
                  label="Restore"
                  confirmLabel="Restore it"
                  question="Put it back?"
                  disabled={busy}
                  onConfirm={() => void onRestore()}
                />
              ) : (
                <ConfirmButton
                  label="Delete product"
                  confirmLabel="Hide it"
                  question="Hide from the storefront?"
                  disabled={busy}
                  onConfirm={() => void onDelete()}
                />
              )
            }
          />
        </div>
      )}
    </>
  );
}
