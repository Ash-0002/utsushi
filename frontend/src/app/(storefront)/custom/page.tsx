import type { Metadata } from 'next';
import Link from 'next/link';
import { QuoteForm, QuoteRail } from '@/components/storefront/quote';
import { SITE_NAME } from '@/lib/site';

/**
 * Server shell, client island. The heading, the rail and the three framing
 * paragraphs are static HTML; only the form itself ships JavaScript.
 */
export const metadata: Metadata = {
  title: 'Custom print',
  description:
    'Send a model file or just describe what you need. We quote it on WhatsApp — material, printer time and a one-off setup fee. No payment until you approve.',
};

export default function CustomPage() {
  return (
    <div className="uts-container uts-section">
      <p className="font-mono text-2xs uppercase tracking-[0.2em] text-accent">
        Custom print · Noida
      </p>
      <h1 className="mt-4 max-w-[26ch] text-3xl font-bold text-bone md:text-5xl">
        Tell us what is broken.
      </h1>
      <p className="mt-5 max-w-[62ch] text-base leading-relaxed text-muted">
        {SITE_NAME} prints one-off objects to order: a replacement knob, a bracket that is not sold
        any more, a jig for a job nobody makes a jig for. You do not need a 3D model — most
        requests arrive as a photograph and a sentence, and that is enough to quote from.
      </p>
      <p className="mt-3 max-w-[62ch] text-sm leading-relaxed text-dim">
        Three steps, no account.{' '}
        <Link href="/studio" className="text-accent underline underline-offset-4">
          Who prints it
        </Link>
        {' · '}
        <Link href="/policies/shipping" className="text-accent underline underline-offset-4">
          How long it takes
        </Link>
      </p>

      <div className="mt-12 grid gap-10 lg:grid-cols-[minmax(0,1fr)_340px] lg:gap-12">
        <QuoteForm />
        <QuoteRail />
      </div>
    </div>
  );
}
