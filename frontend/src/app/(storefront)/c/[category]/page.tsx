import type { Metadata } from 'next';
import { getCategories, getProducts } from '@/lib/api-client';
import { EmptyState, ProductGrid } from '@/components/storefront';

export const revalidate = 300;

type Params = { category: string };

/**
 * Pre-renders a page per live category. When the API is unreachable at build
 * time this returns nothing and every category falls back to on-demand ISR.
 */
export async function generateStaticParams(): Promise<Params[]> {
  const result = await getCategories();
  if (!result.ok) return [];
  return result.data.map((category) => ({ category: category.slug }));
}

export async function generateMetadata({
  params,
}: {
  params: Promise<Params>;
}): Promise<Metadata> {
  const { category: slug } = await params;
  const result = await getCategories();
  const match = result.ok ? result.data.find((c) => c.slug === slug) : undefined;
  if (!match) return { title: slug };
  return {
    title: match.name,
    description: match.description || undefined,
  };
}

export default async function CategoryPage({ params }: { params: Promise<Params> }) {
  const { category: slug } = await params;

  const [categoriesResult, productsResult] = await Promise.all([
    getCategories(),
    getProducts({ category: slug, sort: 'newest', limit: 48 }),
  ]);

  const category = categoriesResult.ok
    ? categoriesResult.data.find((item) => item.slug === slug)
    : undefined;
  const products = productsResult.ok ? productsResult.data : [];

  /*
   * An unknown slug is not a 404 here: the category list may simply have
   * failed to load. The page falls back to the slug as a heading and lets the
   * product list speak for itself.
   */
  const heading = category?.name ?? slug.replace(/-/g, ' ');

  return (
    <div className="uts-container py-10 md:py-14">
      <header>
        <p className="font-mono text-2xs uppercase tracking-[0.2em] text-dim">Category</p>
        <h1 className="mt-3 text-3xl font-bold capitalize text-bone md:text-4xl">{heading}</h1>
        {category?.description ? (
          <p className="mt-3 max-w-[56ch] text-sm text-muted">{category.description}</p>
        ) : null}
      </header>

      <div className="mt-8">
        {products.length > 0 ? (
          <ProductGrid products={products} />
        ) : (
          <EmptyState
            title={productsResult.ok ? 'Nothing in here yet' : 'This category did not load'}
            body={
              productsResult.ok
                ? 'This category has no objects listed at the moment. The rest of the shop does.'
                : 'The shop API did not answer. Reload, or message us and we will send photographs and prices.'
            }
            action={{ href: '/shop', label: 'See everything' }}
            offerWhatsapp={!productsResult.ok}
          />
        )}
      </div>
    </div>
  );
}
