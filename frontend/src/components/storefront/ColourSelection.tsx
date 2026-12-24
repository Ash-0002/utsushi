'use client';

import { createContext, useContext, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import type { Product, Variant } from '@/types';
import { ProductMedia } from './ProductMedia';

interface ColourState {
  selected: Variant | null;
  /** True once the visitor has chosen a colour; before that the gallery leads. */
  picked: boolean;
  choose: (variant: Variant) => void;
}

const ColourContext = createContext<ColourState | null>(null);

function firstSelectable(variants: readonly Variant[]): Variant | null {
  const ordered = [...variants].sort((a, b) => a.position - b.position);
  return ordered.find((variant) => variant.isAvailable) ?? ordered[0] ?? null;
}

/** Holds the chosen colour so the gallery and the buy box stay in step. */
export function ColourProvider({
  variants,
  children,
}: {
  variants: readonly Variant[];
  children: ReactNode;
}) {
  const [selected, setSelected] = useState<Variant | null>(() => firstSelectable(variants));
  const [picked, setPicked] = useState(false);

  const value = useMemo<ColourState>(
    () => ({
      selected,
      picked,
      choose: (variant) => {
        setSelected(variant);
        setPicked(true);
      },
    }),
    [selected, picked],
  );

  return <ColourContext.Provider value={value}>{children}</ColourContext.Provider>;
}

export function useColour(): ColourState {
  const state = useContext(ColourContext);
  if (!state) throw new Error('useColour needs a ColourProvider above it.');
  return state;
}

/**
 * The main product image. It shows the gallery's first image until a colour is
 * picked; a picked colour that has its own image swaps it in, and one without
 * keeps the gallery image. With JavaScript off the first image is what renders.
 */
export function ProductHero({
  product,
  fallback,
  sizes,
}: {
  product: Pick<Product, 'name'>;
  fallback: Parameters<typeof ProductMedia>[0]['media'];
  sizes: string;
}) {
  const { selected, picked } = useColour();
  const colourImage = picked && selected?.imageUrl ? selected.imageUrl : null;

  const media = colourImage
    ? {
        id: `colour-${selected?.id ?? ''}`,
        url: colourImage,
        alt: `${product.name}, ${selected?.colourName ?? ''}`,
        kind: 'plain' as const,
        position: 0,
      }
    : fallback;

  return <ProductMedia media={media} fallbackAlt={product.name} priority sizes={sizes} />;
}
