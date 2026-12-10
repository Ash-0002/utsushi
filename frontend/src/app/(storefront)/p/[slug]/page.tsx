import Link from 'next/link';
import { notFound } from 'next/navigation';
import type { Metadata } from 'next';
import { getProduct, getProducts } from '@/lib/api-client';
import { EmptyState, ProductGrid, ProductMedia } from '@/components/storefront';
import { ProductPurchase } from '@/components/storefront/ProductPurchase';
import { Badge } from '@/components/ui';
import { formatPaise } from '@/lib/money';
import { formatLayerHeight, formatPrintTime, leadTimeLabel } from '@/lib/specs';
import type { Media, Product } from '@/types';

export const revalidate = 300;

type Params = { slug: string };

const MEDIA_KIND_LABEL: Record<Media['kind'], string> = {
  plain: 'Plain',
  in_use: 'In use',
  in_hand: 'In hand',
  scale: 'Scale',
  macro: 'Macro',
};

export async function generateStaticParams(): Promise<Params[]> {
  const result = await getProducts({ limit: 48, sort: 'newest' });
  if (!result.ok) return [];
  return result.data.map((product) => ({ slug: product.slug }));
}

export async function generateMetadata({
  params,
}: {
  params: Promise<Params>;
}): Promise<Metadata> {
  const { slug } = await params;
  const result = await getProduct(slug);
  if (!result.ok) return { title: slug.replace(/-/g, ' ') };
  const { product } = result.data;
  return {
    title: product.name,
    description: product.description.slice(0, 160),
  };
}

function specRows(product: Product): ReadonlyArray<[string, string]> {
  return [
    ['Material', product.material],
    ['Layer height', `${formatLayerHeight(product.layerHeightMm)} mm`],
    ['Weight', `${product.weightG} g`],
    ['Print time', formatPrintTime(product.printTimeMinutes)],
    ['Dimensions', product.dimensionsMm ? `${product.dimensionsMm} mm` : '—'],
    ['Heat limit', product.heatLimitC ? `${product.heatLimitC} °C` : '—'],
    ['Lead time', leadTimeLabel(product)],
  ];
}

export default async function ProductPage({ params }: { params: Promise<Params> }) {
  const { slug } = await params;
  const result = await getProduct(slug);

  if (!result.ok) {
    /* A withdrawn product must 404. An unreachable API must not. */
    if (result.error.code === 'NOT_FOUND') notFound();
    return (
      <div className="uts-container py-16">
        <EmptyState
          title="This page did not load"
          body="The shop API did not answer, so the object's specs and price are not available right now. Reload the page, or message us for the details."
          action={{ href: `/p/${slug}`, label: 'Retry' }}
          offerWhatsapp
        />
      </div>
    );
  }

  const { product, related } = result.data;
  const media = [...(product.media ?? [])].sort((a, b) => a.position - b.position);
  const hero = media[0] ?? product.thumbnail ?? null;
  const rest = media.slice(1, 4);

  return (
    <div className="pb-28 lg:pb-0">
      <div className="uts-container py-8 md:py-12">
        <nav aria-label="Breadcrumb" className="font-mono text-2xs uppercase text-dim">
          <Link href="/shop" className="hover:text-bone">
            Shop
          </Link>
          {product.categorySlug ? (
            <>
              <span aria-hidden="true"> / </span>
              <Link href={`/c/${product.categorySlug}`} className="hover:text-bone">
                {product.categoryName ?? product.categorySlug}
              </Link>
            </>
          ) : null}
        </nav>

        <div className="mt-6 grid gap-8 lg:grid-cols-[1.15fr_1fr] lg:gap-12">
          <div>
            <ProductMedia
              media={hero}
              fallbackAlt={product.name}
              priority
              sizes="(min-width: 1024px) 640px, 100vw"
            />
            {rest.length > 0 ? (
              <ul className="mt-3 grid grid-cols-3 gap-3">
                {rest.map((item) => (
                  <li key={item.id}>
                    <ProductMedia
                      media={item}
                      fallbackAlt={product.name}
                      sizes="(min-width: 1024px) 200px, 33vw"
                    />
                    <p className="mt-2 font-mono text-2xs uppercase text-dim">
                      {MEDIA_KIND_LABEL[item.kind] ?? item.kind}
                    </p>
                  </li>
                ))}
              </ul>
            ) : null}
          </div>

          <div>
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone={product.material === 'PETG' ? 'second' : 'outline'}>
                {product.material}
              </Badge>
              {product.isMadeToOrder ? <Badge tone="outline">Made to order</Badge> : null}
            </div>

            <h1 className="mt-4 text-3xl font-bold leading-tight text-bone md:text-4xl">
              {product.name}
            </h1>

            {product.compareAtPaise ? (
              <p className="mt-3 font-mono text-xs text-dim">
                Was <span className="line-through">{formatPaise(product.compareAtPaise)}</span>
              </p>
            ) : null}

            {product.description ? (
              <p className="mt-5 max-w-[60ch] text-base text-muted">{product.description}</p>
            ) : null}

            <div className="mt-7">
              <ProductPurchase product={product} />
            </div>

            <h2 className="mt-10 font-mono text-2xs font-bold uppercase tracking-[0.14em] text-dim">
              Specification
            </h2>
            <dl className="mt-3 overflow-hidden rounded-lg border border-line">
              {specRows(product).map(([label, value], index) => (
                <div
                  key={label}
                  className={`flex items-center justify-between gap-4 px-4 py-3 ${
                    index % 2 === 0 ? 'bg-panel' : 'bg-band'
                  }`}
                >
                  <dt className="font-mono text-2xs uppercase text-dim">{label}</dt>
                  <dd className="font-mono text-sm text-bone">{value}</dd>
                </div>
              ))}
            </dl>
          </div>
        </div>
      </div>

      {related.length > 0 ? (
        <section className="uts-section border-t border-line bg-band">
          <div className="uts-container">
            <h2 className="font-mono text-sm font-bold uppercase tracking-[0.14em] text-dim">
              Printed alongside it
            </h2>
            <div className="mt-6">
              <ProductGrid products={related} roundWithCustomTile={false} />
            </div>
          </div>
        </section>
      ) : null}
    </div>
  );
}
