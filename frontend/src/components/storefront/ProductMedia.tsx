import Image from 'next/image';
import { cn } from '@/lib/cn';
import type { Media } from '@/types';

export interface ProductMediaProps {
  media: Media | null;
  /** Used when the media row has no alt text of its own. */
  fallbackAlt: string;
  sizes: string;
  priority?: boolean;
  className?: string;
}

/** next/image only accepts absolute https URLs or app-local paths. */
function isRenderable(url: string | undefined): url is string {
  if (!url) return false;
  return url.startsWith('https://') || url.startsWith('/');
}

/**
 * The image well. A product with no media gets a dashed placeholder with the
 * layer-line motif, never a broken image.
 */
export function ProductMedia({
  media,
  fallbackAlt,
  sizes,
  priority = false,
  className,
}: ProductMediaProps) {
  const well = cn('relative aspect-square w-full overflow-hidden rounded uts-well', className);

  if (!media || !isRenderable(media.url)) {
    return (
      <div className={cn(well, 'border border-dashed border-line-2')} aria-hidden="true">
        <div className="uts-layers absolute inset-0 opacity-60" />
        <span className="absolute inset-x-0 bottom-3 text-center font-mono text-2xs uppercase text-dim">
          Photo coming
        </span>
      </div>
    );
  }

  return (
    <div className={well}>
      <Image
        src={media.url}
        alt={media.alt || fallbackAlt}
        fill
        sizes={sizes}
        priority={priority}
        className="object-cover"
      />
    </div>
  );
}
