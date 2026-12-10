import type { Metadata } from 'next';
import Link from 'next/link';
import { buttonClasses } from '@/components/ui';
import { SITE_NAME } from '@/lib/site';

/**
 * Static by design: nothing on this page comes from the API, so it costs one
 * HTML file and renders with the API down.
 *
 * Photo wells are placeholders. Every `data-picture-slot` below marks a frame
 * waiting for a real photograph — none of them are stock images, and none of
 * them claim a number we have not counted. Where a figure belongs, the copy
 * carries a bracketed [n] until someone fills it in.
 */
export const metadata: Metadata = {
  title: 'The studio',
  description:
    'Two developers, one printer and a flat in Noida. Why the shop is called Utsushi and how it got here.',
};

interface PictureSlot {
  slot: string;
  caption: string;
  ratio: string;
}

const PAIR_PICTURE: PictureSlot = {
  slot: 'studio-pair',
  caption: 'The two of us, at the desk the printer shares.',
  ratio: 'aspect-[4/3]',
};

const PRINTER_PICTURE: PictureSlot = {
  slot: 'printer-mid-print',
  caption: 'The printer mid-print, nozzle down, layers going on.',
  ratio: 'aspect-[4/3]',
};

const SHELF_PICTURE: PictureSlot = {
  slot: 'filament-shelf',
  caption: 'The filament shelf. Every colour on the site lives here.',
  ratio: 'aspect-[4/3]',
};

const HISTORY: readonly { when: string; what: string }[] = [
  {
    when: 'Before',
    what: 'Two developer jobs, a flat in Noida, and a bookshelf with nothing on it that fitted.',
  },
  {
    when: 'The printer',
    what: 'One machine, bought to make a single bracket. It has not been switched off for long since.',
  },
  {
    when: 'The friends',
    what: 'Friends asked for a phone stand, a cable clip, a replacement knob. We printed [n] of them for free.',
  },
  {
    when: 'The shop',
    what: 'The free prints stopped scaling, so the prints got a price, a page and a print queue.',
  },
] as const;

export default function StudioPage() {
  return (
    <>
      <section className="border-b border-line">
        <div className="uts-container py-16 md:py-24">
          <p className="font-mono text-2xs uppercase tracking-[0.2em] text-accent">
            Noida · Two people · One printer
          </p>
          <h1 className="mt-5 max-w-[24ch] text-display font-bold text-bone">
            A shop the size of a desk.
          </h1>
          <p className="mt-6 max-w-[60ch] text-base leading-relaxed text-muted">
            {SITE_NAME} is two developers and one 3D printer in a flat in Noida. There is no
            warehouse, no shelf of stock and nobody in a dispatch department. When you order
            something, one of us slices it, starts the print and packs the result.
          </p>
        </div>
      </section>

      <section className="uts-section border-b border-line bg-band">
        <div className="uts-container grid gap-10 lg:grid-cols-[minmax(0,1fr)_minmax(0,420px)] lg:items-start">
          <div>
            <h2 className="font-mono text-sm font-bold uppercase tracking-[0.14em] text-dim">
              The name
            </h2>
            <p className="mt-6 flex flex-wrap items-baseline gap-4">
              <span lang="ja" className="text-5xl font-bold leading-none text-bone">
                写し
              </span>
              <span className="font-mono text-sm uppercase tracking-[0.2em] text-accent">
                utsushi
              </span>
            </p>
            <p className="mt-6 max-w-[56ch] leading-relaxed text-muted">
              <span lang="ja">写し</span> is Japanese for <em>a copy</em> — a thing transcribed
              from one form into another. That is the whole job of a 3D printer: it reads a model
              and copies it into plastic, layer by layer, until the file is an object you can hold.
            </p>
            <p className="mt-4 max-w-[56ch] leading-relaxed text-muted">
              We liked that the name describes the machine rather than us, and that it says nothing
              about being a factory. A copy is made one at a time, and ours are too.
            </p>
          </div>

          <PictureWell {...PAIR_PICTURE} />
        </div>
      </section>

      <section className="uts-section border-b border-line">
        <div className="uts-container">
          <h2 className="font-mono text-sm font-bold uppercase tracking-[0.14em] text-dim">
            How we got here
          </h2>
          <ol className="mt-8 grid gap-4 md:grid-cols-2">
            {HISTORY.map((entry, index) => (
              <li
                key={entry.when}
                className="relative overflow-hidden rounded-lg border border-line bg-panel p-5"
              >
                <div aria-hidden="true" className="uts-layers absolute inset-x-0 bottom-0 h-12 opacity-40" />
                <p className="relative font-mono text-2xs font-bold uppercase tracking-[0.1em] text-accent">
                  {String(index + 1).padStart(2, '0')} · {entry.when}
                </p>
                <p className="relative mt-3 text-sm leading-relaxed text-muted">{entry.what}</p>
              </li>
            ))}
          </ol>
          <p className="mt-6 max-w-[60ch] text-sm leading-relaxed text-dim">
            That is the honest version. The shop has been open for [n] months, the catalogue is
            deliberately small, and everything on it has been printed at least [n] times before it
            went on a page.
          </p>
        </div>
      </section>

      <section className="uts-section border-b border-line bg-band">
        <div className="uts-container">
          <h2 className="font-mono text-sm font-bold uppercase tracking-[0.14em] text-dim">
            Where the work happens
          </h2>
          <div className="mt-8 grid gap-4 md:grid-cols-2">
            <PictureWell {...PRINTER_PICTURE} />
            <PictureWell {...SHELF_PICTURE} />
          </div>
          <p className="mt-6 max-w-[60ch] text-sm leading-relaxed text-muted">
            One printer means one queue. It also means we see every object before it is packed, and
            a print that comes off the plate badly gets printed again rather than posted.
          </p>
        </div>
      </section>

      <section className="uts-section">
        <div className="uts-container grid gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,360px)] lg:items-center">
          <div>
            <h2 className="text-2xl font-bold text-bone md:text-3xl">
              Got something that needs printing?
            </h2>
            <p className="mt-4 max-w-[56ch] leading-relaxed text-muted">
              A broken knob, a bracket that does not exist any more, a part you have a photo of and
              no file for. Describe it, add a photo if you have one, and we will send a price. Most
              of what comes through the custom form is not a model file, and that is fine.
            </p>
          </div>
          <div className="flex flex-wrap gap-3 lg:justify-end">
            <Link href="/custom" className={buttonClasses('primary', 'lg')}>
              Ask for a quote
            </Link>
            <Link href="/shop" className={buttonClasses('ghost', 'lg')}>
              See the shop
            </Link>
          </div>
        </div>
      </section>
    </>
  );
}

/**
 * A dashed well standing in for a photograph we have not shot yet. The
 * `data-picture-slot` attribute names the frame so the photo can be dropped in
 * without hunting through the markup.
 */
function PictureWell({ slot, caption, ratio }: PictureSlot) {
  return (
    <figure>
      <div
        data-picture-slot={slot}
        className={`uts-well flex ${ratio} w-full items-center justify-center rounded-lg border border-dashed border-line-2`}
      >
        <span className="px-6 text-center font-mono text-2xs uppercase tracking-[0.18em] text-dim">
          Photo to come
          <span className="mt-2 block normal-case tracking-normal text-dim">{slot}</span>
        </span>
      </div>
      <figcaption className="mt-3 text-sm text-muted">{caption}</figcaption>
    </figure>
  );
}
