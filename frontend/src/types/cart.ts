/** The localStorage cart. Ids and quantities only — never prices. */

export interface CartLine {
  productId: string;
  variantId: string;
  quantity: number;
}

export interface Cart {
  v: 1;
  lines: CartLine[];
  updatedAt: number;
}
