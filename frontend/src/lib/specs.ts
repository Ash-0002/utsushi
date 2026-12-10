/**
 * Spec formatting. The specs are the selling point, so they get their own
 * vocabulary: mono, terse, always the same order.
 */

import type { Product } from '@/types';

/** 0.24 → "0.24", 0.2 → "0.20". Layer heights always read as two decimals. */
export function formatLayerHeight(mm: number): string {
  const hundredths = Math.round(mm * 100);
  const whole = Math.trunc(hundredths / 100);
  const rest = Math.abs(hundredths % 100);
  return `${whole}.${rest < 10 ? `0${rest}` : rest}`;
}

/** `PLA+ / 0.24 / 66 G` */
export function specLine(product: Pick<Product, 'material' | 'layerHeightMm' | 'weightG'>): string {
  return `${product.material} / ${formatLayerHeight(product.layerHeightMm)} / ${product.weightG} G`;
}

/** 242 → "4H 02M". Print time is a spec, not a duration a person waits for. */
export function formatPrintTime(minutes: number): string {
  const total = Math.max(0, Math.trunc(minutes));
  const hours = Math.trunc(total / 60);
  const mins = total % 60;
  if (hours === 0) return `${mins}M`;
  return `${hours}H ${mins < 10 ? `0${mins}` : mins}M`;
}

/** "Ships in 4 days" / "Made to order". Every card carries one. */
export function leadTimeLabel(product: Pick<Product, 'leadTimeDays' | 'isMadeToOrder'>): string {
  if (product.leadTimeDays > 0) {
    return `Ships in ${product.leadTimeDays} ${product.leadTimeDays === 1 ? 'day' : 'days'}`;
  }
  return product.isMadeToOrder ? 'Made to order' : 'Ships this week';
}

/** The first image worth showing, or null when the product has no media yet. */
export function primaryMedia(product: Product) {
  const ordered = [...(product.media ?? [])].sort((a, b) => a.position - b.position);
  return ordered[0] ?? product.thumbnail ?? null;
}
