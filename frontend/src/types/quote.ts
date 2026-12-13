/** Custom print request DTOs. Mirrors docs/API_FLOW.md POST /quotes. */

/** Mirrors `quotes_material_check` in migration 0005. */
export type QuoteMaterial = 'PLA+' | 'PETG' | 'TPU' | 'unsure';
/** Mirrors `quotes_finish_check` in migration 0005. */
export type QuoteFinish = 'draft' | 'standard' | 'fine';

/** `POST /api/v1/quotes` -> `201 { "reference": "Q-0007" }`. */
export interface CreatedQuote {
  reference: string;
}

export interface QuoteSubmission {
  name: string;
  phone: string;
  description: string;
  material: QuoteMaterial;
  colourName?: string;
  finish: QuoteFinish;
  quantity: number;
  neededBy?: string;
  /** Key of the uploaded model file, from POST /uploads/sign. */
  fileKey?: string;
  fileName?: string;
  fileSizeBytes?: number;
  /** Keys of uploaded reference photos, at most four. */
  referenceKeys?: string[];
}
