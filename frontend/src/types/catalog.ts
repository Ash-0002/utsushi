/** Catalogue DTOs. These mirror docs/API_FLOW.md field for field. */

export type Material = 'PLA+' | 'PETG' | 'TPU';

export type ProductSort = 'newest' | 'price_asc' | 'price_desc' | 'fastest';

export type ProductStatus = 'draft' | 'active' | 'archived';

export type MediaKind = 'plain' | 'in_use' | 'in_hand' | 'scale' | 'macro';

export interface Category {
  id: string;
  slug: string;
  name: string;
  description: string;
  position: number;
  isActive: boolean;
  productCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface Variant {
  id: string;
  colourName: string;
  colourHex: string;
  sku?: string;
  priceDeltaPaise: number;
  isAvailable: boolean;
  position: number;
  /** The one picture shown when this colour is selected; null when it has none. */
  imageUrl?: string | null;
}

export interface Media {
  id: string;
  url: string;
  alt: string;
  kind: MediaKind;
  width?: number;
  height?: number;
  position: number;
}

export interface Product {
  id: string;
  slug: string;
  categoryId: string;
  categorySlug?: string;
  categoryName?: string;
  name: string;
  description: string;
  material: Material;
  layerHeightMm: number;
  weightG: number;
  printTimeMinutes: number;
  dimensionsMm: string;
  heatLimitC: number;
  /** Integer paise. ₹499 is 49900. */
  pricePaise: number;
  /** Integer paise, or null when the product is not on offer. */
  compareAtPaise: number | null;
  leadTimeDays: number;
  isMadeToOrder: boolean;
  status: ProductStatus;
  position: number;
  variants: Variant[];
  media: Media[];
  /**
   * List responses (GET /products) carry a single `thumbnail` instead of the
   * full `media` array — see the example payload in docs/API_FLOW.md.
   */
  thumbnail?: Media | null;
  createdAt: string;
  updatedAt: string;
}

/** GET /products/:slug → { data: { product, related } } */
export interface ProductDetail {
  product: Product;
  related: Product[];
}

/** Query string for GET /products. */
export interface ProductQuery {
  category?: string | string[];
  material?: Material | Material[];
  colour?: string;
  minPaise?: number;
  maxPaise?: number;
  sort?: ProductSort;
  page?: number;
  limit?: number;
}
