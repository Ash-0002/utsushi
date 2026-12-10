import Link from 'next/link';
import { cn } from '@/lib/cn';
import type { Category } from '@/types';

/** Counts stay hidden until the numbers flatter us. */
const COUNT_FLOOR = 6;

export interface CategoryTileProps {
  category: Category;
  className?: string;
}

export function CategoryTile({ category, className }: CategoryTileProps) {
  return (
    <Link
      href={`/c/${category.slug}`}
      className={cn(
        'group relative flex min-h-[132px] flex-col justify-between overflow-hidden rounded-lg border border-line bg-panel p-4 transition-[transform,border-color] duration-[180ms] hover:-translate-y-[5px] hover:border-accent',
        className,
      )}
    >
      <div className="uts-layers absolute inset-x-0 bottom-0 h-16 opacity-40" />
      <div className="relative flex items-start justify-between gap-3">
        <h3 className="text-lg font-bold text-bone">{category.name}</h3>
        {category.productCount >= COUNT_FLOOR ? (
          <span className="font-mono text-2xs text-muted">{category.productCount}</span>
        ) : null}
      </div>
      {category.description ? (
        <p className="relative mt-3 line-clamp-2 text-sm text-muted">{category.description}</p>
      ) : null}
    </Link>
  );
}
