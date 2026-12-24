/**
 * Admin-only costing. One pure function, integer paise out.
 *
 *   filament    = weightG / 1000 * pricePerKg
 *   electricity = printTimeMinutes / 60 * watts / 1000 * ratePerKwh
 *   cost        = filament + electricity + extra
 *
 * Everything stays in floating paise until the very end and is rounded to a
 * whole paisa once, so three small roundings never add up to a rupee.
 */

export interface CostInput {
  weightG: number;
  printTimeMinutes: number;
  /** The colour's own filament price when set, else the product's. */
  filamentPricePerKgPaise: number | null;
  /** The shop-wide electricity rate. Null or 0 means "not filled in yet". */
  ratePerKwhPaise: number | null;
  printerWatts: number;
  extraCostPaise: number;
}

export interface CostResult {
  /** Null while an input the sum depends on is missing. */
  costPaise: number | null;
  /** Plain names of what to fill in, e.g. "filament price per kg". */
  missing: string[];
}

export function productCost(input: CostInput): CostResult {
  const missing: string[] = [];
  const price = input.filamentPricePerKgPaise;
  const rate = input.ratePerKwhPaise;
  if (price === null || !Number.isFinite(price)) missing.push('filament price per kg');
  if (rate === null || !Number.isFinite(rate) || rate <= 0) {
    missing.push('electricity rate in Settings');
  }
  if (missing.length > 0 || price === null || rate === null) {
    return { costPaise: null, missing };
  }

  const filament = (input.weightG / 1000) * price;
  const electricity =
    (input.printTimeMinutes / 60) * (input.printerWatts / 1000) * rate;
  const cost = filament + electricity + input.extraCostPaise;
  return { costPaise: Math.round(cost), missing: [] };
}
