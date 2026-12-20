import Image from 'next/image';
import { getInstagramPosts } from '@/lib/api-client';
import { INSTAGRAM_URL } from '@/lib/reels';

/**
 * next/image refuses a host that next.config.mjs does not name, and throws
 * while rendering, which would take the whole home page down. Covers the
 * owner pastes in come from anywhere, so anything we cannot vouch for is drawn
 * with a plain <img> instead.
 */
function canOptimise(src: string): boolean {
  if (src.startsWith('/')) return true;
  const media = process.env.NEXT_PUBLIC_MEDIA_BASE_URL;
  try {
    const host = new URL(src).hostname;
    return media ? host === new URL(media).hostname : true;
  } catch {
    return false;
  }
}

/**
 * Posts from the print room, chosen in the admin panel. Links out to
 * Instagram rather than embedding, because an embed costs an API token and
 * loads a tracker on every visit.
 *
 * Renders nothing until there is at least one post to show, and also when the
 * API is down: an empty strip of placeholder boxes looks like a broken page,
 * not an unfinished one.
 */
export async function StudioReels() {
  const result = await getInstagramPosts();
  const posts = result.ok ? result.data : [];
  if (posts.length === 0) return null;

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
          {posts.map((post) => {
            const alt = post.caption?.trim() || 'A post from our Instagram';
            return (
              <li key={post.id}>
                <a
                  href={post.linkUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="group block overflow-hidden rounded border border-line bg-panel-2 transition-[border-color] hover:border-accent"
                >
                  <span className="relative block aspect-[4/5]">
                    {canOptimise(post.imageUrl) ? (
                      <Image
                        src={post.imageUrl}
                        alt={alt}
                        fill
                        sizes="(min-width: 1024px) 230px, (min-width: 640px) 33vw, 50vw"
                        className="object-cover"
                      />
                    ) : (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img
                        src={post.imageUrl}
                        alt={alt}
                        loading="lazy"
                        className="absolute inset-0 h-full w-full object-cover"
                      />
                    )}
                  </span>
                </a>
              </li>
            );
          })}
        </ul>
      </div>
    </section>
  );
}
