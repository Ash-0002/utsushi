/*
 * ⚠ DRAFT POLICY PAGES — NOT LEGAL ADVICE.
 *
 * The copy in ./content.ts was written to be clear to a customer, not to be
 * relied on in a dispute. It has not been reviewed by a lawyer. The legal
 * entity, address, email, GSTIN and effective date are bracketed placeholders
 * that must be filled in by a person before launch. See the longer note at the
 * top of ./content.ts.
 */

import type { Metadata } from 'next';
import Link from 'next/link';
import { notFound } from 'next/navigation';
import { whatsappLink } from '@/lib/site';
import { getShopConfig } from '@/lib/shop-config';
import {
  POLICIES,
  POLICY_SLUGS,
  isPolicySlug,
  withShippingCosts,
  type PolicySlug,
} from './content';

type Params = { slug: string };

/*
 * These four pages now read live shipping settings, so they are revalidated
 * on the same 300s window as the rest of the storefront. Without this a
 * build run while the API was down would bake in the no-figures fallback
 * and keep serving it forever.
 */
export const revalidate = 300;

/** Four slugs, known at build time; the copy is filled in per request. */
export function generateStaticParams(): Params[] {
  return POLICY_SLUGS.map((slug) => ({ slug }));
}

export async function generateMetadata({
  params,
}: {
  params: Promise<Params>;
}): Promise<Metadata> {
  const { slug } = await params;
  if (!isPolicySlug(slug)) return { title: 'Policy' };
  const doc = POLICIES[slug];
  return { title: doc.title, description: doc.summary };
}

export default async function PolicyPage({ params }: { params: Promise<Params> }) {
  const { slug } = await params;
  if (!isPolicySlug(slug)) notFound();

  /*
   * Live shipping figures, so this page cannot drift from what checkout
   * actually charges. getShopConfig returns null rather than throwing when
   * the API is unreachable, and the shipping section then describes the
   * shape of the fee without naming a number it cannot verify.
   */
  const doc = withShippingCosts(POLICIES[slug], await getShopConfig());
  const wa = whatsappLink(`Hi, I have a question about your ${doc.title.toLowerCase()} policy.`);

  return (
    <div className="uts-container uts-section">
      <div className="grid gap-10 lg:grid-cols-[220px_minmax(0,1fr)] lg:gap-14">
        <nav aria-label="Policies" className="lg:sticky lg:top-24 lg:self-start">
          <h2 className="font-mono text-2xs font-bold uppercase tracking-[0.18em] text-dim">
            Policies
          </h2>
          <ul className="mt-4 space-y-1">
            {POLICY_SLUGS.map((candidate) => (
              <li key={candidate}>
                <PolicyLink slug={candidate} current={candidate === doc.slug} />
              </li>
            ))}
          </ul>
        </nav>

        <article className="min-w-0 max-w-[68ch]">
          <p className="font-mono text-2xs uppercase tracking-[0.2em] text-accent">
            Effective {doc.effective}
          </p>
          <h1 className="mt-3 text-3xl font-bold text-bone md:text-4xl">{doc.title}</h1>
          <p className="mt-4 text-base leading-relaxed text-muted">{doc.summary}</p>

          <div className="mt-10 space-y-10">
            {doc.sections.map((section) => (
              <section key={section.heading}>
                <h2 className="text-lg font-bold text-bone md:text-xl">{section.heading}</h2>
                {section.paragraphs?.map((paragraph) => (
                  <p key={paragraph.slice(0, 48)} className="mt-4 leading-relaxed text-muted">
                    {paragraph}
                  </p>
                ))}
                {section.bullets ? (
                  <ul className="mt-4 space-y-3">
                    {section.bullets.map((bullet) => (
                      <li key={bullet.slice(0, 48)} className="flex gap-3 leading-relaxed text-muted">
                        <span aria-hidden="true" className="mt-2 h-1.5 w-1.5 shrink-0 rounded-full bg-accent" />
                        <span>{bullet}</span>
                      </li>
                    ))}
                  </ul>
                ) : null}
              </section>
            ))}
          </div>

          <footer className="mt-14 rounded-lg border border-line bg-panel px-5 py-5">
            <p className="font-mono text-2xs uppercase tracking-[0.18em] text-dim">
              Anything unclear
            </p>
            <p className="mt-3 text-sm leading-relaxed text-muted">
              Ask before you order rather than after. We answer on WhatsApp faster than on email,
              and a question about fit or finish is never a bother.
            </p>
            <div className="mt-4 flex flex-wrap gap-4 text-sm">
              {wa ? (
                <a
                  href={wa}
                  rel="noopener noreferrer"
                  className="font-mono text-xs uppercase tracking-[0.1em] text-accent hover:underline"
                >
                  WhatsApp us
                </a>
              ) : null}
              <Link
                href="/custom"
                className="font-mono text-xs uppercase tracking-[0.1em] text-accent hover:underline"
              >
                Ask for a quote
              </Link>
            </div>
          </footer>
        </article>
      </div>
    </div>
  );
}

function PolicyLink({ slug, current }: { slug: PolicySlug; current: boolean }) {
  return (
    <Link
      href={`/policies/${slug}`}
      aria-current={current ? 'page' : undefined}
      className={
        current
          ? 'flex min-h-tap items-center rounded border-l-2 border-l-accent bg-panel px-3 font-mono text-xs uppercase tracking-[0.1em] text-bone'
          : 'flex min-h-tap items-center rounded border-l-2 border-l-transparent px-3 font-mono text-xs uppercase tracking-[0.1em] text-muted hover:text-bone'
      }
    >
      {POLICIES[slug].title}
    </Link>
  );
}
