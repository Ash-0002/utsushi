import Link from 'next/link';
import { notFound } from 'next/navigation';
import type { Metadata } from 'next';
import { getProduct, getProducts } from '@/lib/api-client';
import { EmptyState, ProductGrid, ProductMedia } from '@/components/storefront';
import { ColourProvider, ProductHero } from '@/components/storefront/ColourSelection';
import { ProductPurchase } from '@/components/storefront/ProductPurchase';
import { formatLayerHeight, formatPrintTime, leadTimeLabel } from '@/lib/specs';
import type { Product } from '@/types';

export const revalidate = 300;

type Params = { slug: string };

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

/**
 * The three facts a buyer actually decides on. Everything else is behind
 * "More details", because a seven-row table above the fold buries the
 * add-to-cart button under numbers most people never read.
 */
function chips(product: Product): readonly string[] {
  const size = product.dimensionsMm ? `${product.dimensionsMm} mm` : `${product.weightG} g`;
  return [product.material, `Print ${formatPrintTime(product.printTimeMinutes)}`, size];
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
  const rest = media.slice(1, 5);

  return (
    <div className="pb-28 lg:pb-0">
      <div className="uts-container py-8 md:py-12">
        <nav aria-label="Breadcrumb" className="font-mono text-2xs uppercase tracking-[0.12em] text-dim">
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

        <ColourProvider variants={product.variants}>
          <div className="mt-6 grid gap-8 lg:grid-cols-[1.15fr_1fr] lg:gap-12">
            <div>
              <ProductHero
                product={product}
                fallback={hero}
                sizes="(min-width: 1024px) 640px, 100vw"
              />
              {rest.length > 0 ? (
                <ul className="mt-3 grid grid-cols-4 gap-3">
                  {rest.map((item) => (
                    <li key={item.id}>
                      <ProductMedia
                        media={item}
                        fallbackAlt={product.name}
                        sizes="(min-width: 1024px) 150px, 25vw"
                      />
                    </li>
                  ))}
                </ul>
              ) : null}
            </div>

            <div>
              <h1 className="text-3xl font-bold leading-tight text-bone md:text-4xl">
                {product.name}
              </h1>

              {product.description ? (
                <p className="mt-4 max-w-[60ch] text-base text-muted">{product.description}</p>
              ) : null}

              <ul className="mt-6 flex flex-wrap gap-2">
                {chips(product).map((chip) => (
                  <li
                    key={chip}
                    className="rounded border border-line px-3 py-[7px] font-mono text-2xs uppercase tracking-[0.1em] text-dim"
                  >
                    {chip}
                  </li>
                ))}
              </ul>

              <div className="mt-7">
                <ProductPurchase product={product} />
              </div>

              <details className="mt-7 border-t border-line pt-5">
                <summary className="cursor-pointer font-mono text-2xs font-bold uppercase tracking-[0.14em] text-muted marker:content-none">
                  More details
                </summary>
                <dl className="mt-4 overflow-hidden rounded border border-line">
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
              </details>
            </div>
          </div>
        </ColourProvider>
      </div>

      {related.length > 0 ? (
        <section className="uts-section border-t border-line bg-band">
          <div className="uts-container">
            <h2 className="border-b border-line pb-3 font-mono text-xs font-bold uppercase tracking-[0.16em] text-muted">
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
