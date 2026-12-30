/**
 * GET /api/v1/shop-config — the handful of settings the storefront may see.
 * Mirrors service.ShopConfig in backend/internal/service/settings_service.go;
 * a field added there has to be added here on purpose.
 */

export interface ShopConfig {
  whatsappNumber: string;
  upiVpa: string;
  upiPayeeName: string;
  acceptingOrders: boolean;
  /** Integer paise. Charged per order unless the subtotal clears the threshold. */
  flatShippingPaise: number;
  /**
   * Integer paise. A subtotal greater than OR EQUAL TO this ships free, and a
   * value of 0 disables free shipping entirely — the same rule the server
   * applies when it prices an order (order_service.go). Any copy that states
   * the threshold must be generated from this number, never from a constant.
   */
  freeShippingThresholdPaise: number;
  dispatchDaysMin: number;
  dispatchDaysMax: number;
  /** True when the server has PayU switched on. Says nothing about credentials. */
  onlinePayment: boolean;
}
