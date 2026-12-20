/**
 * Admin DTOs. These mirror the admin section of docs/API_FLOW.md.
 *
 * Fields the contract does not pin down exactly (the dashboard aggregate, the
 * payment reference) are optional here, so a backend that ships a slightly
 * thinner payload renders instead of crashing.
 */

import type {
  Material,
  Media,
  MediaKind,
  OrderEvent,
  OrderItem,
  OrderStatus,
  PageMeta,
  PaymentStatus,
  Product,
  ProductStatus,
  Variant,
} from '@/types';

/* ------------------------------------------------------------------- auth */

export type AdminRole = 'owner';

/** GET /admin/auth/me */
export interface AdminUser {
  id: string;
  name: string;
  email: string;
  role: AdminRole | string;
}

export interface LoginBody {
  email: string;
  password: string;
}

/* -------------------------------------------------------------- dashboard */

export interface DashboardRevenue {
  todayPaise: number;
  weekPaise: number;
}

export interface LowAvailabilityVariant {
  productId: string;
  productName: string;
  variantId: string;
  colourName: string;
  colourHex: string;
}

/** GET /admin/dashboard */
export interface AdminDashboard {
  /** Keyed by order status. A status with no orders may be absent. */
  orderCounts: Partial<Record<OrderStatus, number>>;
  revenue: DashboardRevenue;
  newQuotes: number;
  /** The five oldest orders that are not shipped, delivered or cancelled. */
  oldestUnfulfilled: AdminOrderListItem[];
  lowAvailabilityVariants?: LowAvailabilityVariant[];
}

/* ----------------------------------------------------------------- orders */

export interface AdminOrderListItem {
  id: string;
  orderNumber: string;
  customerName: string;
  phone: string;
  city?: string;
  itemCount?: number;
  subtotalPaise?: number;
  shippingPaise?: number;
  discountPaise?: number;
  promoCode?: string | null;
  totalPaise: number;
  status: OrderStatus;
  paymentStatus: PaymentStatus;
  dispatchBy?: string | null;
  createdAt: string;
}

/** GET /admin/orders/:id — items, events and the full address. */
export interface AdminOrderDetail extends AdminOrderListItem {
  email?: string | null;
  addressLine1: string;
  addressLine2?: string | null;
  state: string;
  pincode: string;
  paymentMethod?: string;
  paymentRef?: string | null;
  channel?: string;
  customerNote?: string | null;
  adminNote?: string | null;
  items: OrderItem[];
  events: OrderEvent[];
  updatedAt?: string;
}

/**
 * What every admin order endpoint actually returns: GET, and the status,
 * payment and note PATCHes alike.
 *
 * Worth a named type rather than inlining it, because the detail page once
 * treated this envelope AS the order and crashed on `order.items`. A type
 * that matches the wire makes that a compile error instead of a blank screen.
 */
export interface AdminOrderEnvelope {
  order: AdminOrderDetail;
  /**
   * The moves legal from the order's current status, decided by the server.
   * The client renders buttons from this rather than from a state machine of
   * its own, so the two cannot drift apart.
   */
  allowedTransitions: OrderStatus[];
}

export interface OrderListQuery {
  status?: OrderStatus | '';
  paymentStatus?: PaymentStatus | '';
  /** Order number or phone. */
  q?: string;
  page?: number;
  limit?: number;
}

/** PATCH /admin/orders/:id/status */
export interface StatusChangeBody {
  to: OrderStatus;
  note?: string;
}

/** PATCH /admin/orders/:id/payment */
export interface PaymentChangeBody {
  paymentStatus: PaymentStatus;
  paymentRef?: string;
}

/* --------------------------------------------------------------- products */

/** GET /admin/products[/:id] — the catalogue record, soft-deletes included. */
export interface AdminProduct extends Product {
  deletedAt?: string | null;
}

export interface ProductListQuery {
  status?: ProductStatus | '';
  q?: string;
  page?: number;
  limit?: number;
}

export interface VariantWrite {
  id?: string;
  colourName: string;
  colourHex: string;
  priceDeltaPaise: number;
  isAvailable: boolean;
  position: number;
}

export interface MediaWrite {
  id?: string;
  url: string;
  alt: string;
  kind: MediaKind;
  width?: number;
  height?: number;
  position: number;
}

/**
 * POST /admin/products and PATCH /admin/products/:id.
 * Every amount is integer paise; the form converts the rupees an admin types
 * at the edge of the form, never here.
 */
export interface ProductWrite {
  name: string;
  slug: string;
  categoryId: string | null;
  description: string;
  material: Material;
  layerHeightMm: number;
  weightG: number;
  printTimeMinutes: number;
  dimensionsMm: string;
  heatLimitC: number | null;
  pricePaise: number;
  compareAtPaise: number | null;
  leadTimeDays: number;
  isMadeToOrder: boolean;
  status: ProductStatus;
  position: number;
  variants: VariantWrite[];
  media: MediaWrite[];
}

/* ------------------------------------------------------------- categories */

export interface CategoryWrite {
  name: string;
  slug: string;
  description: string;
  position: number;
  isActive: boolean;
}

/* --------------------------------------------------------------- settings */

export const SETTING_KEYS = [
  'whatsapp_number',
  'upi_vpa',
  'upi_payee_name',
  'flat_shipping_paise',
  'free_shipping_threshold_paise',
  'dispatch_days_min',
  'dispatch_days_max',
  'shop_announcement',
  'accepting_orders',
] as const;

export type SettingKey = (typeof SETTING_KEYS)[number];

/**
 * The settings table is TEXT/TEXT, so every value arrives as a string and is
 * parsed by whoever reads it. PUT takes a partial map; unknown keys are 422.
 */
export type AdminSettings = Partial<Record<SettingKey, string>>;

/* ----------------------------------------------------------------- quotes */

export type QuoteStatus = 'new' | 'quoted' | 'accepted' | 'declined' | 'expired';

export type QuoteFinish = 'draft' | 'standard' | 'fine';

export interface AdminQuote {
  id: string;
  reference: string;
  name: string;
  phone: string;
  email?: string | null;
  description: string;
  material: Material | 'unsure';
  colourName?: string | null;
  finish: QuoteFinish;
  quantity: number;
  neededBy?: string | null;
  fileName?: string | null;
  /** Presigned GET URL, valid fifteen minutes. Detail responses only. */
  fileUrl?: string | null;
  fileSizeBytes?: number | null;
  /** Presigned GET URLs for customer photos. Detail responses only. */
  referenceImageUrls?: string[];
  /** How many photos the customer sent. Present in lists, where the URLs are not. */
  referenceImageCount?: number;
  status: QuoteStatus;
  quotedPricePaise?: number | null;
  adminNote?: string | null;
  createdAt: string;
}

export interface QuoteWrite {
  status: QuoteStatus;
  quotedPricePaise?: number | null;
  adminNote?: string;
}

/* Re-exported so admin screens have one import for their shapes. */
export type { Media, OrderEvent, OrderItem, PageMeta, Variant };

/* -------------------------------------------------------------- instagram */

/** GET /admin/instagram — every post, including hidden ones. */
export interface AdminInstagramPost {
  id: string;
  imageUrl: string;
  linkUrl: string;
  caption?: string | null;
  position: number;
  isActive: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface InstagramWrite {
  imageUrl: string;
  linkUrl: string;
  caption: string;
  /** Left out on create, the server puts the post last. */
  position?: number;
  isActive: boolean;
}

/* ------------------------------------------------------------------ promos */

export type PromoKind = 'percent' | 'flat';

/** GET /admin/promos. `value` is a whole percent, or paise for a flat code. */
export interface AdminPromo {
  id: string;
  code: string;
  description?: string | null;
  kind: PromoKind;
  value: number;
  maxDiscountPaise?: number | null;
  minSubtotalPaise: number;
  startsAt?: string | null;
  expiresAt?: string | null;
  maxUses?: number | null;
  usedCount: number;
  onePerPhone: boolean;
  isActive: boolean;
  createdAt: string;
}

/**
 * A create or patch. On PATCH, an absent key is left alone and an explicit
 * `null` clears an optional limit.
 */
export interface PromoWrite {
  code?: string;
  description?: string;
  kind?: PromoKind;
  value?: number;
  maxDiscountPaise?: number | null;
  minSubtotalPaise?: number;
  startsAt?: string | null;
  expiresAt?: string | null;
  maxUses?: number | null;
  onePerPhone?: boolean;
  isActive?: boolean;
}
