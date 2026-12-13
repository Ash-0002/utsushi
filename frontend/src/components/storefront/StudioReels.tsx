import Image from 'next/image';
import { INSTAGRAM_URL, REELS } from '@/lib/reels';

/**
 * Reels from the print room. Links out to Instagram rather than embedding,
 * because an embed costs an API token and loads a tracker on every visit.
 *
 * Renders nothing until there is at least one reel to show: an empty strip of
 * placeholder boxes looks like a broken page, not an unfinished one.
 */
export function StudioReels() {
  if (REELS.length === 0) return null;

  return (
    <section className="uts-section border-b border-line">
      <div className="uts-container">
        <div className="flex flex-wrap items-baseline justify-between gap-3 border-b border-line pb-3">
          <h2 className="font-mono text-xs font-bold uppercase tracking-[0.16em] text-muted">
            04 / From the print room
          </h2>
          {INSTAGRAM_URL ? (
            <a
              href={INSTAGRAM_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="font-mono text-2xs uppercase tracking-[0.1em] text-accent hover:underline"
            >
              See them all
            </a>
          ) : null}
        </div>

        <ul className="mt-6 grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
          {REELS.map((reel) => (
            <li key={reel.image}>
              <a
                href={reel.href}
                target="_blank"
                rel="noopener noreferrer"
                className="group block overflow-hidden rounded border border-line bg-panel-2 transition-[border-color] hover:border-accent"
              >
                <span className="relative block aspect-[4/5]">
                  <Image
                    src={reel.image}
                    alt={reel.alt}
                    fill
                    sizes="(min-width: 1024px) 230px, (min-width: 640px) 33vw, 50vw"
                    className="object-cover"
                  />
                </span>
              </a>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}
