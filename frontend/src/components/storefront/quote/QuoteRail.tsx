import Link from 'next/link';

/**
 * Static copy, so this stays a server component and costs nothing on the
 * phone that is filling in the form beside it.
 *
 * Deliberately no prices: a quote depends on the model, and a number invented
 * here would be a number we have to argue with later. The build limit and the
 * turn-down list are the two facts that save everybody a round trip.
 */

/** The printer's usable volume, in one piece, in millimetres. */
const BUILD_LIMIT_MM = 256;

const PRICE_PARTS: readonly { title: string; body: string }[] = [
  {
    title: 'Material',
    body: 'What the object weighs, in the material it is printed in. A phone stand is grams; a helmet is not.',
  },
  {
    title: 'Printer time',
    body: 'How long the machine is occupied. Finer layers and taller prints take longer, so they cost more.',
  },
  {
    title: 'Setup',
    body: 'A one-off fee for orienting the model, adding supports, slicing it and checking the first layer. It is charged once per job.',
  },
];

const TURN_DOWNS: readonly string[] = [
  'Anything load-bearing or safety-critical — a part that could hurt somebody if it snaps.',
  'Weapon parts, of any kind.',
  'A copy of somebody else’s product, or a licensed character or logo you do not hold the rights to.',
];

export function QuoteRail() {
  return (
    <aside className="grid content-start gap-4">
      <section className="rounded-lg border border-line bg-panel">
        <h2 className="border-b border-line px-5 py-3 font-mono text-[11px] tracking-widest text-dim">
          HOW PRICING WORKS
        </h2>
        <ul className="divide-y divide-line">
          {PRICE_PARTS.map((part) => (
            <li key={part.title} className="px-5 py-4">
              <p className="font-mono text-2xs font-bold uppercase tracking-[0.1em] text-accent">
                {part.title}
              </p>
              <p className="mt-2 text-sm leading-relaxed text-muted">{part.body}</p>
            </li>
          ))}
        </ul>
        <p className="border-t border-line px-5 py-4 text-sm leading-relaxed text-muted">
          Because setup is charged once, a repeat of the same object costs less than the first one.
          Ten of something is never ten times the price of one.
        </p>
      </section>

      <section className="relative overflow-hidden rounded-lg border border-line bg-panel">
        <div aria-hidden="true" className="uts-layers absolute inset-x-0 bottom-0 h-14 opacity-40" />
        <h2 className="relative border-b border-line px-5 py-3 font-mono text-[11px] tracking-widest text-dim">
          THE BUILD LIMIT
        </h2>
        <div className="relative px-5 py-4">
          <p className="font-mono text-lg font-bold text-bone">
            {BUILD_LIMIT_MM} &times; {BUILD_LIMIT_MM} &times; {BUILD_LIMIT_MM} mm
          </p>
          <p className="mt-2 text-sm leading-relaxed text-muted">
            That is the largest object we can print in one piece. Anything bigger has to be split
            and joined, which we are happy to do — say so and we will quote it that way.
          </p>
        </div>
      </section>

      <section className="rounded-lg border border-line bg-panel">
        <h2 className="border-b border-line px-5 py-3 font-mono text-[11px] tracking-widest text-dim">
          WHAT WE TURN DOWN
        </h2>
        <ul className="space-y-3 px-5 py-4">
          {TURN_DOWNS.map((item) => (
            <li key={item.slice(0, 24)} className="flex gap-3 text-sm leading-relaxed text-muted">
              <span aria-hidden="true" className="mt-2 h-1.5 w-1.5 shrink-0 rounded-full bg-second" />
              <span>{item}</span>
            </li>
          ))}
        </ul>
        <p className="border-t border-line px-5 py-4 text-sm leading-relaxed text-muted">
          If we say no, we say why, and we will usually suggest who can do it instead.{' '}
          <Link href="/policies/terms" className="text-accent underline underline-offset-4">
            The terms
          </Link>{' '}
          spell this out.
        </p>
      </section>

      <section className="rounded-lg border border-line bg-panel px-5 py-4">
        <h2 className="font-mono text-[11px] tracking-widest text-dim">YOUR FILE STAYS YOURS</h2>
        <p className="mt-3 text-sm leading-relaxed text-muted">
          A model you send is used to print your order and nothing else. It is never published,
          never printed for anybody else, and deleted 180 days after the quote goes quiet.{' '}
          <Link href="/policies/privacy" className="text-accent underline underline-offset-4">
            How we handle it
          </Link>
          .
        </p>
      </section>
    </aside>
  );
}
