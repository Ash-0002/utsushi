// import Image from 'next/image'; // bring back together with the commented-out <Image> below
import Link from 'next/link';
import { getCategories, getProducts } from '@/lib/api-client';
import { buttonClasses } from '@/components/ui';
import { CategoryTile, EmptyState, ProductGrid, StudioReels } from '@/components/storefront';

export const revalidate = 300;

const STEPS = [
  {
    n: '01',
    title: 'You order',
    body: 'Pick the object and the colour, and pay by UPI.',
    lead: true,
  },
  {
    n: '02',
    title: 'We print it',
    body: 'It goes on the printer that week, in PLA, PLA+, PETG.',
    lead: false,
  },
  {
    n: '03',
    title: 'It ships',
    body: 'Dispatched from Noida in three to five days.',
    lead: false,
  },
] as const;

/** `01 / CATEGORIES` with an optional link on the right, over a hairline. */
function SectionHead({
  index,
  title,
  href,
  linkLabel,
}: {
  index: string;
  title: string;
  href?: string;
  linkLabel?: string;
}) {
  return (
    <div className="flex flex-wrap items-baseline justify-between gap-3 border-b border-line pb-3">
      <h2 className="font-mono text-xs font-bold uppercase tracking-[0.16em] text-muted">
        {index} / {title}
      </h2>
      {href && linkLabel ? (
        <Link
          href={href}
          className="font-mono text-2xs uppercase tracking-[0.1em] text-accent hover:underline"
        >
          {linkLabel}
        </Link>
      ) : null}
    </div>
  );
}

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
        <div className="uts-container grid items-center gap-10 py-14 md:py-20 lg:grid-cols-[1.1fr_1fr] lg:gap-14">
          <div>
            <p className="font-mono text-2xs uppercase tracking-[0.2em] text-accent">
              {'// Made to order in Noida'}
            </p>
            <h1 className="mt-5 max-w-[14ch] text-display font-bold text-bone">
              Nothing here exists yet.
            </h1>
            <p className="mt-6 max-w-[52ch] text-base text-muted">
              Every object is printed after you order it, in the colour you pick. That is why the
              shelf is empty and the choice is not.
            </p>
            <div className="mt-9 flex flex-wrap gap-3">
              <Link href="/shop" className={buttonClasses('primary', 'lg')}>
                Browse the shop
              </Link>
              <Link href="/custom" className={buttonClasses('ghost', 'lg')}>
                Upload an .stl
              </Link>
            </div>
          </div>

          <div className="flex gap-4">
            <div
              aria-hidden="true"
              className="uts-layers w-4 shrink-0 rounded border border-line"
            />
            <div className="relative aspect-[4/5] w-full overflow-hidden rounded-lg border border-line bg-panel-2">
              {/* <Image
                src="/demo/poster-suzuka.webp"
                alt="The Suzuka circuit poster, printed in red on cream"
                fill
                priority
                sizes="(min-width: 1024px) 520px, 100vw"
                className="object-cover"
              /> */}
            </div>
          </div>
        </div>
      </section>

      <section className="uts-section border-b border-line bg-band">
        <div className="uts-container">
          <SectionHead index="01" title="Categories" href="/shop" linkLabel="All objects" />
          {categories.length > 0 ? (
            <div className="mt-6 grid grid-cols-2 gap-3 lg:grid-cols-4 lg:gap-4">
              {categories.map((category) => (
                <CategoryTile key={category.id} category={category} />
              ))}
              {/*
               * The sixth tile. Five real categories leave a hole in a
               * four-column grid, and "send your own file" is the one thing
               * a visitor who found nothing should see next.
               */}
              <Link
                href="/custom"
                className="group relative flex min-h-[132px] flex-col justify-between overflow-hidden rounded-lg border border-accent/40 bg-accent/5 p-4 transition-[transform,border-color] duration-[180ms] hover:-translate-y-[5px] hover:border-accent"
              >
                <div className="uts-layers absolute inset-x-0 bottom-0 h-16 opacity-30" />
                <h3 className="relative text-lg font-bold text-accent">Your own file</h3>
                <p className="relative font-mono text-2xs uppercase tracking-[0.1em] text-muted">
                  Quote in a day
                </p>
              </Link>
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
          <SectionHead index="02" title="New this week" href="/shop" linkLabel="See all" />
          <div className="mt-6">
            {newest.length > 0 ? (
              <ProductGrid products={newest} roundWithCustomTile={false} />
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
          <h2 className="font-mono text-xs font-bold uppercase tracking-[0.16em] text-muted">
            03 / How it works
          </h2>
          <ol className="mt-7 grid gap-6 md:grid-cols-3">
            {STEPS.map((step) => (
              <li
                key={step.n}
                className={`border-l-2 pl-5 ${step.lead ? 'border-accent' : 'border-line-2'}`}
              >
                <p
                  className={`font-mono text-2xs uppercase tracking-[0.14em] ${
                    step.lead ? 'text-accent' : 'text-dim'
                  }`}
                >
                  Step {step.n}
                </p>
                <h3 className="mt-2 text-lg font-bold text-bone">{step.title}</h3>
                <p className="mt-2 text-sm text-muted">{step.body}</p>
              </li>
            ))}
          </ol>
        </div>
      </section>

      <StudioReels />
    </>
  );
}
