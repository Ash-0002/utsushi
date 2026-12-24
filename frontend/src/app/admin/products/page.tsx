/**
 * /admin/products — the catalogue, drafts and archived rows included.
 */

'use client';

import Link from 'next/link';
import { useCallback, useEffect, useState } from 'react';
import { Badge, Input, Select, buttonClasses } from '@/components/ui';
import { formatPaise, percentOff } from '@/lib/money';
import { listProducts } from '@/lib/admin-api';
import {
  EmptyPanel,
  ErrorPanel,
  FilterBar,
  LoadingRows,
  PageHeader,
  Pager,
  formatMinutes,
} from '@/components/admin';
import type { AdminProduct } from '@/types/admin';
import type { ApiErrorBody, PageMeta, ProductStatus } from '@/types';

const LIMIT = 20;

const STATUS_OPTIONS = [
  { value: '', label: 'Any status' },
  { value: 'draft', label: 'draft' },
  { value: 'active', label: 'active' },
  { value: 'archived', label: 'archived' },
];

/** "20% off" beside the price when a compare-at price is set. */
function OffBadge({ product }: { product: AdminProduct }) {
  const off = percentOff(product.pricePaise, product.compareAtPaise);
  return off ? (
    <Badge tone="accent" className="ml-2">
      {off}% off
    </Badge>
  ) : null;
}

export default function AdminProductsPage() {
  const [status, setStatus] = useState<ProductStatus | ''>('');
  const [search, setSearch] = useState('');
  const [debounced, setDebounced] = useState('');
  const [page, setPage] = useState(1);

  const [rows, setRows] = useState<AdminProduct[] | null>(null);
  const [meta, setMeta] = useState<PageMeta | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(search.trim()), 350);
    return () => window.clearTimeout(timer);
  }, [search]);

  useEffect(() => {
    setPage(1);
  }, [status, debounced]);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void (async () => {
      const result = await listProducts({ status, q: debounced, page, limit: LIMIT });
      if (cancelled) return;
      setLoading(false);
      if (result.ok) {
        setRows(result.data);
        setMeta(result.meta ?? null);
      } else {
        setRows(null);
        setError(result.error);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [status, debounced, page, attempt]);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  const filtered = status !== '' || search !== '' || debounced !== '';
  const resetFilters = useCallback(() => {
    setStatus('');
    setSearch('');
    setDebounced('');
    setPage(1);
  }, []);

  return (
    <>
      <PageHeader
        title="Products"
        subtitle="Drafts and archived rows are listed here; the storefront shows neither."
        actions={
          <Link href="/admin/products/new" className={buttonClasses('primary', 'md')}>
            New product
          </Link>
        }
      />

      <FilterBar active={filtered} onReset={resetFilters} className="sm:grid-cols-2">
        <Select
          id="product-status"
          label="Status"
          value={status}
          options={STATUS_OPTIONS}
          onChange={(e) => setStatus(e.target.value as ProductStatus | '')}
        />
        <Input
          id="product-search"
          label="Search"
          type="search"
          placeholder="pen cup"
          hint="Name or slug."
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
      </FilterBar>

      {loading && rows === null ? (
        <LoadingRows rows={6} />
      ) : error ? (
        <ErrorPanel error={error} what="load the catalogue" onRetry={retry} />
      ) : !rows || rows.length === 0 ? (
        <EmptyPanel
          title={status || debounced ? 'Nothing matches' : 'No products yet'}
          body="A product needs a name, a price, specs and one colour before it can go live."
          action={
            <Link href="/admin/products/new" className={buttonClasses('ghost', 'md')}>
              Add the first one
            </Link>
          }
        />
      ) : (
        <>
          <div className="hidden overflow-x-auto rounded-lg border border-line bg-panel sm:block">
            <table className="w-full border-collapse text-left">
              <caption className="sr-only">Products</caption>
              <thead>
                <tr className="border-b border-line">
                  {['Product', 'Status', 'Material', 'Price', 'Print', 'Lead', 'Colours'].map(
                    (heading) => (
                      <th
                        key={heading}
                        scope="col"
                        className="px-3 py-2 font-mono text-2xs font-bold uppercase tracking-[0.1em] text-dim"
                      >
                        {heading}
                      </th>
                    ),
                  )}
                </tr>
              </thead>
              <tbody>
                {rows.map((product) => (
                  <tr key={product.id} className="border-b border-line last:border-b-0">
                    <td className="px-3 py-3">
                      <Link
                        href={`/admin/products/${product.id}`}
                        className="text-sm text-bone underline-offset-4 hover:text-accent hover:underline"
                      >
                        {product.name}
                      </Link>
                      <span className="mt-1 block font-mono text-2xs text-dim">{product.slug}</span>
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex flex-wrap gap-1">
                        <Badge tone={product.status === 'active' ? 'accent' : 'outline'}>
                          {product.status}
                        </Badge>
                        {product.deletedAt ? <Badge tone="muted">deleted</Badge> : null}
                      </div>
                    </td>
                    <td className="px-3 py-3 font-mono text-xs uppercase text-muted">
                      {product.material}
                    </td>
                    <td className="px-3 py-3 font-mono text-sm tabular-nums text-accent">
                      {formatPaise(product.pricePaise)}
                      <OffBadge product={product} />
                    </td>
                    <td className="px-3 py-3 font-mono text-xs tabular-nums text-muted">
                      {formatMinutes(product.printTimeMinutes)}
                    </td>
                    <td className="px-3 py-3 font-mono text-xs tabular-nums text-muted">
                      {product.leadTimeDays}d
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex flex-wrap gap-1">
                        {product.variants.slice(0, 6).map((variant) => (
                          <span
                            key={variant.id}
                            title={`${variant.colourName}${variant.isAvailable ? '' : ' (unavailable)'}`}
                            aria-hidden="true"
                            className="h-4 w-4 rounded-full border border-line-2"
                            style={{
                              backgroundColor: variant.colourHex,
                              opacity: variant.isAvailable ? 1 : 0.35,
                            }}
                          />
                        ))}
                        <span className="sr-only">
                          {product.variants.map((v) => v.colourName).join(', ')}
                        </span>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <ul className="flex flex-col gap-3 sm:hidden">
            {rows.map((product) => (
              <li key={product.id}>
                <Link
                  href={`/admin/products/${product.id}`}
                  className="block rounded-lg border border-line bg-panel p-3 transition-colors hover:border-accent"
                >
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <p className="truncate text-sm text-bone">{product.name}</p>
                      <p className="font-mono text-2xs text-dim">{product.slug}</p>
                    </div>
                    <span className="font-mono text-sm tabular-nums text-accent">
                      {formatPaise(product.pricePaise)}
                      <OffBadge product={product} />
                    </span>
                  </div>
                  <div className="mt-3 flex flex-wrap items-center gap-2">
                    <Badge tone={product.status === 'active' ? 'accent' : 'outline'}>
                      {product.status}
                    </Badge>
                    {product.deletedAt ? <Badge tone="muted">deleted</Badge> : null}
                    <span className="font-mono text-2xs uppercase text-dim">
                      {product.material} · {formatMinutes(product.printTimeMinutes)} ·{' '}
                      {product.leadTimeDays}d
                    </span>
                  </div>
                </Link>
              </li>
            ))}
          </ul>

          <Pager
            page={meta?.page ?? page}
            totalPages={meta?.totalPages ?? 1}
            total={meta?.total}
            busy={loading}
            onPage={setPage}
          />
        </>
      )}
    </>
  );
}
