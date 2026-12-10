import Link from 'next/link';
import type { Metadata } from 'next';
import { getCategories, getProducts } from '@/lib/api-client';
import { EmptyState, ProductGrid } from '@/components/storefront';
import { ProductCardSkeleton } from '@/components/ui';
import { cn } from '@/lib/cn';
import type { Material, ProductQuery, ProductSort } from '@/types';

export const revalidate = 300;

export const metadata: Metadata = {
  title: 'Shop',
  description: 'Every object currently on the printer, with its material, layer height and weight.',
};

const SORTS: ReadonlyArray<{ value: ProductSort; label: string }> = [
  { value: 'newest', label: 'Newest' },
  { value: 'price_asc', label: 'Price ↑' },
  { value: 'price_desc', label: 'Price ↓' },
  { value: 'fastest', label: 'Fastest' },
];

const MATERIALS: readonly Material[] = ['PLA+', 'PETG', 'TPU'];

const PAGE_LIMIT = 12;

type RawParams = Record<string, string | string[] | undefined>;

function first(value: string | string[] | undefined): string | undefined {
  return Array.isArray(value) ? value[0] : value;
}

function parseSort(value: string | undefined): ProductSort {
  const match = SORTS.find((sort) => sort.value === value);
  return match ? match.value : 'newest';
}

function parsePage(value: string | undefined): number {
  const n = Number.parseInt(value ?? '1', 10);
  return Number.isFinite(n) && n >= 1 ? n : 1;
}

function parseMaterial(value: string | undefined): Material | undefined {
  return MATERIALS.find((material) => material === value);
}

/** Filters are plain links, so the grid works with JavaScript still loading. */
function href(current: RawParams, overrides: Record<string, string | undefined>): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(current)) {
    const single = first(value);
    if (single) params.set(key, single);
  }
  for (const [key, value] of Object.entries(overrides)) {
    if (value === undefined) params.delete(key);
    else params.set(key, value);
  }
  params.delete('page');
  const qs = params.toString();
  return qs ? `/shop?${qs}` : '/shop';
}

function chip(active: boolean): string {
  return cn(
    'inline-flex min-h-tap items-center rounded border px-3 font-mono text-2xs uppercase tracking-[0.1em] transition-colors',
    active
      ? 'border-accent bg-accent text-accent-ink'
      : 'border-line-2 text-muted hover:border-accent hover:text-accent',
  );
}

export default async function ShopPage({
  searchParams,
}: {
  searchParams: Promise<RawParams>;
}) {
  const params = await searchParams;

  const sort = parseSort(first(params.sort));
  const page = parsePage(first(params.page));
  const category = first(params.category);
  const material = parseMaterial(first(params.material));

  const query: ProductQuery = { sort, page, limit: PAGE_LIMIT };
  if (category) query.category = category;
  if (material) query.material = material;

  const [categoriesResult, productsResult] = await Promise.all([
    getCategories(),
    getProducts(query),
  ]);

  const categories = categoriesResult.ok ? categoriesResult.data : [];
  const products = productsResult.ok ? productsResult.data : [];
  const meta = productsResult.ok ? productsResult.meta : undefined;
  const failed = !productsResult.ok;
  const filtered = Boolean(category || material);

  return (
    <div className="uts-container py-10 md:py-14">
      <header>
        <h1 className="text-3xl font-bold text-bone md:text-4xl">Shop</h1>
        <p className="mt-3 max-w-[56ch] text-sm text-muted">
          Nothing is held in stock. Every object here goes on the printer after you order it.
        </p>
      </header>

      <div className="mt-8 grid gap-8 lg:grid-cols-[220px_1fr]">
        <aside aria-label="Filters" className="lg:sticky lg:top-24 lg:self-start">
          <div className="space-y-6">
            <div>
              <h2 className="font-mono text-2xs font-bold uppercase text-dim">Category</h2>
              <ul className="mt-3 flex flex-wrap gap-2 lg:flex-col">
                <li>
                  <Link href={href(params, { category: undefined })} className={chip(!category)}>
                    All
                  </Link>
                </li>
                {categories.map((item) => (
                  <li key={item.id}>
                    <Link
                      href={href(params, { category: item.slug })}
                      className={chip(category === item.slug)}
                    >
                      {item.name}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>

            <div>
              <h2 className="font-mono text-2xs font-bold uppercase text-dim">Material</h2>
              <ul className="mt-3 flex flex-wrap gap-2 lg:flex-col">
                <li>
                  <Link href={href(params, { material: undefined })} className={chip(!material)}>
                    Any
                  </Link>
                </li>
                {MATERIALS.map((item) => (
                  <li key={item}>
                    <Link
                      href={href(params, { material: item })}
                      className={chip(material === item)}
                    >
                      {item}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>

            <div>
              <h2 className="font-mono text-2xs font-bold uppercase text-dim">Sort</h2>
              <ul className="mt-3 flex flex-wrap gap-2 lg:flex-col">
                {SORTS.map((item) => (
                  <li key={item.value}>
                    <Link
                      href={href(params, { sort: item.value })}
                      className={chip(sort === item.value)}
                    >
                      {item.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>

            {filtered ? (
              <Link href="/shop" className={chip(false)}>
                Clear filters
              </Link>
            ) : null}
          </div>
        </aside>

        <section aria-label="Products">
          {products.length > 0 ? (
            <>
              <ProductGrid products={products} />
              {meta && meta.totalPages > 1 ? (
                <nav aria-label="Pages" className="mt-10 flex items-center justify-between gap-3">
                  <PageLink params={params} page={page - 1} disabled={page <= 1} label="← Previous" />
                  <p className="font-mono text-2xs uppercase text-dim">
                    Page {meta.page} / {meta.totalPages}
                  </p>
                  <PageLink
                    params={params}
                    page={page + 1}
                    disabled={page >= meta.totalPages}
                    label="Next →"
                  />
                </nav>
              ) : null}
            </>
          ) : failed ? (
            <>
              <EmptyState
                title="The catalogue did not load"
                body="The shop API did not answer. Reload the page, or send us a message and we will send you photographs and prices."
                action={{ href: '/shop', label: 'Retry' }}
                offerWhatsapp
              />
              <div
                aria-hidden="true"
                className="mt-8 grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 lg:gap-4"
              >
                {Array.from({ length: 4 }, (_, index) => (
                  <ProductCardSkeleton key={index} />
                ))}
              </div>
            </>
          ) : (
            <EmptyState
              title={filtered ? 'Nothing matches those filters' : 'The shop is still warming up'}
              body={
                filtered
                  ? 'Clear the filters to see everything that is currently on the printer.'
                  : 'No objects are listed yet. Send us a file or a photograph and we will quote it.'
              }
              action={
                filtered
                  ? { href: '/shop', label: 'Clear filters' }
                  : { href: '/custom', label: 'Send a file' }
              }
            />
          )}
        </section>
      </div>
    </div>
  );
}

function PageLink({
  params,
  page,
  disabled,
  label,
}: {
  params: RawParams;
  page: number;
  disabled: boolean;
  label: string;
}) {
  if (disabled) {
    return (
      <span className="inline-flex min-h-tap items-center rounded border border-line px-4 font-mono text-2xs uppercase text-dim">
        {label}
      </span>
    );
  }
  const target = href(params, {});
  const joiner = target.includes('?') ? '&' : '?';
  return (
    <Link
      href={`${target}${joiner}page=${page}`}
      className="inline-flex min-h-tap items-center rounded border border-line-2 px-4 font-mono text-2xs uppercase text-bone hover:border-accent hover:text-accent"
    >
      {label}
    </Link>
  );
}
