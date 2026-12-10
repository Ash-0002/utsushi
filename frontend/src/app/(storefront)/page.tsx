import Link from 'next/link';
import { getCategories, getProducts } from '@/lib/api-client';
import { buttonClasses } from '@/components/ui';
import { CategoryTile, EmptyState, ProductGrid } from '@/components/storefront';
import { SITE_NAME } from '@/lib/site';

export const revalidate = 300;

const MATERIALS = [
  {
    name: 'PLA+',
    use: 'Desk objects, display pieces',
    temp: 'Up to 55 °C',
    note: 'Crisp detail, matte finish',
  },
  {
    name: 'PETG',
    use: 'Kitchen, bathroom, outdoors',
    temp: 'Up to 75 °C',
    note: 'Tougher, slight sheen',
  },
  {
    name: 'TPU',
    use: 'Grips, feet, gaskets',
    temp: 'Up to 70 °C',
    note: 'Flexible, grippy',
  },
] as const;

const STEPS = [
  { n: '01', title: 'You order', body: 'Pick the object and the colour. Nothing is held in stock.' },
  { n: '02', title: 'It prints', body: 'It goes on the printer that week, at the layer height on the page.' },
  { n: '03', title: 'It ships', body: 'Packed, photographed and couriered from Noida.' },
] as const;

export default async function HomePage() {
  const [categoriesResult, newestResult] = await Promise.all([
    getCategories(),
    getProducts({ sort: 'newest', limit: 4 }),
  ]);

  const categories = categoriesResult.ok ? categoriesResult.data : [];
  const newest = newestResult.ok ? newestResult.data : [];

  return (
    <>
      <section className="border-b border-line">
        <div className="uts-container py-16 md:py-24">
          <p className="font-mono text-2xs uppercase tracking-[0.2em] text-accent">
            Noida · Made to order
          </p>
          <h1 className="mt-5 max-w-[22ch] text-display font-bold text-bone">
            Small objects, printed to spec.
          </h1>
          <p className="mt-6 max-w-[56ch] text-base text-muted">
            {SITE_NAME} prints everyday things one at a time. Every product page carries the
            material, the layer height, the weight and the print time, because that is the
            difference between a print and a parcel from a reseller.
          </p>
          <div className="mt-9 flex flex-wrap gap-3">
            <Link href="/shop" className={buttonClasses('primary', 'lg')}>
              Browse the shop
            </Link>
            <Link href="/custom" className={buttonClasses('ghost', 'lg')}>
              Send your own file
            </Link>
          </div>
        </div>
      </section>

      <section className="uts-section border-b border-line bg-band">
        <div className="uts-container">
          <h2 className="font-mono text-sm font-bold uppercase tracking-[0.14em] text-dim">
            Categories
          </h2>
          {categories.length > 0 ? (
            <div className="mt-6 grid grid-cols-2 gap-3 lg:grid-cols-4 lg:gap-4">
              {categories.map((category) => (
                <CategoryTile key={category.id} category={category} />
              ))}
            </div>
          ) : (
            <div className="mt-6">
              <EmptyState
                title="Categories are not loading"
                body="The catalogue could not be reached just now. The shop page may still work, and WhatsApp always does."
                action={{ href: '/shop', label: 'Try the shop' }}
                offerWhatsapp
              />
            </div>
          )}
        </div>
      </section>

      <section className="uts-section border-b border-line">
        <div className="uts-container">
          <div className="flex flex-wrap items-baseline justify-between gap-3">
            <h2 className="font-mono text-sm font-bold uppercase tracking-[0.14em] text-dim">
              New this week
            </h2>
            <Link
              href="/shop"
              className="font-mono text-2xs uppercase tracking-[0.1em] text-accent hover:underline"
            >
              Everything →
            </Link>
          </div>
          <div className="mt-6">
            {newest.length > 0 ? (
              <ProductGrid products={newest} />
            ) : (
              <EmptyState
                title="No objects to show yet"
                body="Either the catalogue is empty or the shop API did not answer. Send us a file and we will quote it either way."
                action={{ href: '/custom', label: 'Send a file' }}
                offerWhatsapp
              />
            )}
          </div>
        </div>
      </section>

      <section className="uts-section border-b border-line bg-band">
        <div className="uts-container">
          <h2 className="font-mono text-sm font-bold uppercase tracking-[0.14em] text-dim">
            Materials
          </h2>
          <div className="mt-6 overflow-x-auto rounded-lg border border-line">
            <table className="w-full min-w-[520px] border-collapse text-left">
              <thead>
                <tr className="border-b border-line bg-panel">
                  <th scope="col" className="px-4 py-3 text-2xs font-bold uppercase text-dim">
                    Material
                  </th>
                  <th scope="col" className="px-4 py-3 text-2xs font-bold uppercase text-dim">
                    Good for
                  </th>
                  <th scope="col" className="px-4 py-3 text-2xs font-bold uppercase text-dim">
                    Heat
                  </th>
                  <th scope="col" className="px-4 py-3 text-2xs font-bold uppercase text-dim">
                    Feel
                  </th>
                </tr>
              </thead>
              <tbody>
                {MATERIALS.map((material) => (
                  <tr key={material.name} className="border-b border-line last:border-b-0">
                    <td className="px-4 py-3 font-mono text-sm font-bold text-accent">
                      {material.name}
                    </td>
                    <td className="px-4 py-3 text-sm text-muted">{material.use}</td>
                    <td className="px-4 py-3 font-mono text-xs text-muted">{material.temp}</td>
                    <td className="px-4 py-3 text-sm text-muted">{material.note}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </section>

      <section className="uts-section">
        <div className="uts-container grid gap-6 md:grid-cols-3">
          {STEPS.map((step) => (
            <div key={step.n} className="relative overflow-hidden rounded-lg border border-line bg-panel p-5">
              <div className="uts-layers absolute inset-x-0 bottom-0 h-12 opacity-40" />
              <p className="relative font-mono text-2xs font-bold uppercase text-accent">{step.n}</p>
              <h3 className="relative mt-3 text-lg font-bold text-bone">{step.title}</h3>
              <p className="relative mt-2 text-sm text-muted">{step.body}</p>
            </div>
          ))}
        </div>
      </section>
    </>
  );
}
