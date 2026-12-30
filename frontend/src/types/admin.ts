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

/** A colour the owner marked unavailable. */
export interface LowAvailabilityVariant {
  productId: string;
  productName: string;
  productSlug: string;
  colourName: string;
  colourHex: string;
}

/** One row of the dashboard's work queue (phone is masked to the last four digits). */
export interface DashboardQueuedOrder {
  id: string;
  orderNumber: string;
  customerName: string;
  phoneLast4: string;
  status: OrderStatus;
  paymentStatus: PaymentStatus;
  totalPaise: number;
  itemCount: number;
  createdAt: string;
}

/** GET /admin/dashboard. Field names match backend/internal/models/dashboard.go. */
export interface AdminDashboard {
  /** Keyed by order status. A status with no orders may be absent. */
  ordersByStatus: Partial<Record<OrderStatus, number>>;
  revenueTodayPaise: number;
  revenueThisWeekPaise: number;
  newQuoteCount: number;
  /** The five oldest orders that are not shipped, delivered or cancelled. */
  oldestUnfulfilled: DashboardQueuedOrder[];
  lowAvailability?: LowAvailabilityVariant[];
  /** Orders per source tag over the last 30 days, busiest first. */
  ordersBySource?: SourceCount[];
}

/** One source tag and how many orders carry it. */
export interface SourceCount {
  source: string;
  count: number;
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
  /** Where the order came from: website, instagram, or a tag the owner typed. */
  source?: string;
  /** Production checklist: lines ticked off, and lines in total. */
  itemsDone?: number;
  itemsTotal?: number;
}

/** A short reference to a linked return or replacement order. */
export interface OrderLink {
  id: string;
  orderNumber: string;
  kind: OrderRelationKind;
  /** Only on `linkedOrders`. */
  status?: OrderStatus;
}

export type OrderRelationKind = 'return' | 'replacement' | 'issue';

/** An order line as the admin sees it, with its production tick. */
export interface AdminOrderItem extends OrderItem {
  isDone?: boolean;
}

/** One trip to PayU for an order. Admin only: the public API never sends these. */
export interface AdminPaymentAttempt {
  id: string;
  txnid: string;
  status: 'pending' | 'success' | 'failure';
  amountPaise: number;
  mode?: string | null;
  providerRef?: string | null;
  bankRef?: string | null;
  /** The bank's reason for a failure, or a warning that needs the owner's attention. */
  errorMessage?: string | null;
  createdAt: string;
  updatedAt: string;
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
  items: AdminOrderItem[];
  events: OrderEvent[];
  /** PayU attempts, newest first. Absent on orders that were never paid online. */
  payments?: AdminPaymentAttempt[];
  updatedAt?: string;
  /** The order this one is a return or replacement for. */
  relatedOrder?: OrderLink;
  /** Orders that are returns or replacements for this one. */
  linkedOrders?: OrderLink[];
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
  source?: string;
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

/** One line of an order entered by hand: a catalogue line or a custom one. */
export interface ManualOrderLineWrite {
  /** Catalogue line. The server prices it; no amount is sent. */
  productId?: string;
  variantId?: string;
  /** Catalogue line at zero, for a replacement. */
  noCharge?: boolean;
  /** Custom line. */
  name?: string;
  unitPricePaise?: number;
  quantity: number;
}

/** POST /admin/orders — an order the owner enters by hand. */
export interface ManualOrderWrite {
  customer: {
    name: string;
    phone: string;
    email?: string;
    addressLine1: string;
    addressLine2?: string;
    city: string;
    state: string;
    pincode: string;
  };
  items: ManualOrderLineWrite[];
  source: string;
  shippingPaise: number;
  paymentStatus: 'pending' | 'paid';
  paymentRef?: string;
  adminNote?: string;
  customerNote?: string;
  relatedOrderId?: string;
  relationKind?: OrderRelationKind;
}

/** PATCH /admin/orders/:id/payment */
export interface PaymentChangeBody {
  paymentStatus: PaymentStatus;
  paymentRef?: string;
}

/* --------------------------------------------------------------- products */

/** GET /admin/products[/:id] — the catalogue record, soft-deletes included. */
export interface AdminVariant extends Variant {
  /** Admin only. Overrides the product's filament price for this colour. */
  filamentPricePerKgPaise?: number | null;
}

export interface AdminProduct extends Product {
  deletedAt?: string | null;
  /** Admin-only costing inputs. The public API never carries these. */
  extraCostPaise?: number;
  filamentPricePerKgPaise?: number | null;
  variants: AdminVariant[];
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
  imageUrl?: string;
  filamentPricePerKgPaise?: number | null;
}

export interface MediaWrite {
  id?: string;
  url: string;
  alt: string;
  kind?: MediaKind;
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
  extraCostPaise: number;
  filamentPricePerKgPaise: number | null;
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
  'electricity_rate_per_kwh_paise',
  'printer_power_watts',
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
