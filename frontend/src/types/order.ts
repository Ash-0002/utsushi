/** Order DTOs. Shapes mirror docs/API_FLOW.md exactly. */

export interface OrderItem {
  id?: string;
  productId?: string;
  variantId?: string;
  productName: string;
  colour?: string;
  material?: string;
  unitPricePaise: number;
  quantity: number;
  lineTotalPaise: number;
}

export interface OrderEvent {
  fromStatus?: string | null;
  toStatus: string;
  note?: string | null;
  createdAt: string;
}

export type OrderStatus =
  | 'received' | 'queued' | 'printing' | 'packed'
  | 'shipped' | 'delivered' | 'cancelled';

export type PaymentStatus = 'pending' | 'paid' | 'refunded' | 'failed';

/** How the customer pays: a manual UPI transfer, or online through PayU. */
export type PaymentMethod = 'upi_manual' | 'payu';

/**
 * What POST /payments/payu/start returns: a form to POST to PayU's page. The
 * hash on it was made on the server, so the fields are sent exactly as given.
 */
export interface PayUForm {
  action: string;
  fields: Record<string, string>;
}

/** What POST /orders returns. */
export interface CreatedOrder {
  orderNumber: string;
  subtotalPaise: number;
  shippingPaise: number;
  /** What a promo code took off the subtotal. 0 when none was used. */
  discountPaise?: number;
  promoCode?: string | null;
  totalPaise: number;
  status: OrderStatus;
  paymentStatus: PaymentStatus;
  /** Absent on orders placed before online payment existed: treat as manual. */
  paymentMethod?: PaymentMethod;
  dispatchBy?: string | null;
  items: OrderItem[];
  /** Empty when the shop has not set a WhatsApp number yet. */
  whatsappUrl: string;
  /**
   * `upi://pay?...` deep link for the manual transfer. Empty when no VPA is
   * configured, exactly like whatsappUrl, so the page has one rule for both.
   */
  upiUri: string;
}

/** What GET /orders/:orderNumber returns. Address and email are stripped. */
export interface TrackedOrder {
  orderNumber: string;
  customerName: string;
  status: OrderStatus;
  paymentStatus: PaymentStatus;
  subtotalPaise: number;
  shippingPaise: number;
  discountPaise?: number;
  promoCode?: string | null;
  totalPaise: number;
  dispatchBy?: string | null;
  items: OrderItem[];
  events?: OrderEvent[];
  createdAt: string;
}

/** The request body. Deliberately carries no prices. */
export interface NewOrderRequest {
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
  items: { productId: string; variantId: string; quantity: number }[];
  note?: string;
  channel: 'whatsapp' | 'web';
  /** What the customer typed. The server decides whether it applies and for how much. */
  promoCode?: string;
  /** Omit for the manual UPI flow. 'payu' needs an email and PayU switched on. */
  paymentMethod?: PaymentMethod;
}

/** POST /promo/preview — the saving to show before the order is placed. */
export interface PromoPreview {
  code: string;
  discountPaise: number;
  message: string;
}

/** One cover on the home page's "From the studio" strip. */
export interface InstagramPostPublic {
  id: string;
  imageUrl: string;
  linkUrl: string;
  caption?: string | null;
}
