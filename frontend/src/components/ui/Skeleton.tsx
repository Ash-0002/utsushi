import { cn } from '@/lib/cn';

export interface SkeletonProps {
  className?: string;
  /** Decorative by default; give it a label when it is the only thing on screen. */
  label?: string;
}

/** A shimmer in the shape of the content it stands in for. Never a spinner. */
export function Skeleton({ className, label }: SkeletonProps) {
  return (
    <div
      className={cn('uts-shimmer rounded bg-panel', className)}
      role={label ? 'status' : 'presentation'}
      aria-label={label}
      aria-hidden={label ? undefined : true}
    />
  );
}

/** The ProductCard's own shape, so the grid does not shift when data lands. */
export function ProductCardSkeleton() {
  return (
    <div className="rounded-lg border border-line bg-panel p-3">
      <Skeleton className="aspect-square w-full rounded" />
      <Skeleton className="mt-4 h-4 w-3/4" />
      <Skeleton className="mt-2 h-3 w-1/3" />
      <div className="mt-4 h-px bg-line" />
      <Skeleton className="mt-4 h-4 w-20" />
    </div>
  );
}
