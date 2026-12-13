/**
 * The custom-print quote: option tables, client-side file rules and
 * validation. The POST /quotes call itself lives in api-client.ts.
 */

import { inRange, isPhone, normalisePhone } from '@/lib/validation';

export type { QuoteFinish, QuoteMaterial } from '@/types';
import type { QuoteFinish, QuoteMaterial } from '@/types';

export interface MaterialOption {
  value: QuoteMaterial;
  name: string;
  blurb: string;
  detail: string;
}

/**
 * "Not sure, advise me" is deliberately an equal option rather than a
 * fallback: most people describing a broken part cannot name a polymer, and
 * forcing a guess produces a wrong quote.
 */
export const MATERIAL_OPTIONS: readonly MaterialOption[] = [
  {
    value: 'PLA+',
    name: 'PLA+',
    blurb: 'Desk objects, display pieces',
    detail: 'Crisp detail, matte finish. Softens in a parked car.',
  },
  {
    value: 'PETG',
    name: 'PETG',
    blurb: 'Kitchen, bathroom, outdoors',
    detail: 'Tougher and more heat-tolerant, slight sheen.',
  },
  {
    value: 'TPU',
    name: 'TPU',
    blurb: 'Grips, feet, gaskets',
    detail: 'Flexible and grippy. Slower to print.',
  },
  {
    value: 'unsure',
    name: 'Not sure, advise me',
    blurb: 'Tell us what it has to survive',
    detail: 'We pick the material with the quote and say why.',
  },
] as const;

export interface FinishOption {
  value: QuoteFinish;
  name: string;
  layerMm: string;
  blurb: string;
}

export const FINISH_OPTIONS: readonly FinishOption[] = [
  { value: 'draft', name: 'Draft', layerMm: '0.28', blurb: 'Fastest and cheapest. Visible layers.' },
  { value: 'standard', name: 'Standard', layerMm: '0.20', blurb: 'What we use unless you say otherwise.' },
  { value: 'fine', name: 'Fine', layerMm: '0.12', blurb: 'Smoothest, for detail. Takes longest.' },
] as const;

export interface ColourOption {
  name: string;
  /**
   * Filament colour, not a theme colour — this is product data, which is why
   * it is a literal here and not a token from tokens.css.
   */
  hex: string;
}

/** The shades we print most often. The exact spool is confirmed in the quote. */
export const COLOUR_OPTIONS: readonly ColourOption[] = [
  { name: 'Bone', hex: '#E8E8E3' },
  { name: 'Charcoal', hex: '#2B2D31' },
  { name: 'Matte black', hex: '#0F1012' },
  { name: 'Grey', hex: '#8C8F94' },
  { name: 'Lime', hex: '#C6F24E' },
  { name: 'Cyan', hex: '#5AC8E8' },
  { name: 'Red', hex: '#C2403A' },
  { name: 'Mustard', hex: '#D8A62A' },
] as const;

/** Chosen when the colour genuinely does not matter. Sent as no colour at all. */
export const COLOUR_ANY = 'No preference';

/* ------------------------------------------------------------- file rules */

/** From docs/STORAGE_AND_MEDIA.md — the server enforces the same two tables. */
export const MODEL_EXTENSIONS = ['.stl', '.3mf', '.step', '.stp'] as const;
export const MAX_MODEL_BYTES = 50 * 1024 * 1024;

export const IMAGE_EXTENSIONS = ['.jpg', '.jpeg', '.png', '.webp'] as const;
export const MAX_IMAGE_BYTES = 8 * 1024 * 1024;

export const MAX_REFERENCE_IMAGES = 4;

/** 184320 → "180 KB". Sizes only; money never goes near this function. */
export function formatBytes(bytes: number): string {
  const n = Math.max(0, Math.trunc(bytes));
  if (n < 1024) return `${n} B`;
  const kb = Math.round(n / 1024);
  if (kb < 1024) return `${kb} KB`;
  const mbTenths = Math.round(n / (1024 * 1024 / 10));
  const whole = Math.trunc(mbTenths / 10);
  const tenth = mbTenths % 10;
  return tenth === 0 ? `${whole} MB` : `${whole}.${tenth} MB`;
}

function extensionOf(filename: string): string {
  const dot = filename.lastIndexOf('.');
  return dot === -1 ? '' : filename.slice(dot).toLowerCase();
}

export interface PickedFile {
  name: string;
  size: number;
}

/** null when the file is acceptable, otherwise the sentence to show. */
export function checkModelFile(file: PickedFile): string | null {
  const ext = extensionOf(file.name);
  if (!MODEL_EXTENSIONS.includes(ext as (typeof MODEL_EXTENSIONS)[number])) {
    return `We can read ${MODEL_EXTENSIONS.join(', ')}. That one is ${ext || 'missing an extension'}.`;
  }
  if (file.size > MAX_MODEL_BYTES) {
    return `That file is ${formatBytes(file.size)}. The limit is ${formatBytes(MAX_MODEL_BYTES)} — send a link instead and we will fetch it.`;
  }
  if (file.size === 0) return 'That file is empty.';
  return null;
}

/** null when the photo is acceptable, otherwise the sentence to show. */
export function checkReferenceImage(file: PickedFile): string | null {
  const ext = extensionOf(file.name);
  if (!IMAGE_EXTENSIONS.includes(ext as (typeof IMAGE_EXTENSIONS)[number])) {
    return `Photos can be ${IMAGE_EXTENSIONS.join(', ')}. That one is ${ext || 'missing an extension'}.`;
  }
  if (file.size > MAX_IMAGE_BYTES) {
    return `${file.name} is ${formatBytes(file.size)}. Photos are capped at ${formatBytes(MAX_IMAGE_BYTES)}.`;
  }
  return null;
}

/* ------------------------------------------------------------- validation */

export interface QuoteFields {
  description: string;
  material: QuoteMaterial;
  colourName: string;
  finish: QuoteFinish;
  quantity: string;
  neededBy: string;
  name: string;
  phone: string;
}

export type QuoteFieldErrors = Partial<Record<keyof QuoteFields | 'file', string>>;

export const MIN_QUANTITY = 1;
export const MAX_QUANTITY = 1000;

/**
 * Same rules as the `POST /quotes` table in docs/API_FLOW.md. A description is
 * required only when no model file is attached, which is what
 * `quotes_body_check` enforces in the database.
 */
export function validateQuote(f: QuoteFields, hasFile: boolean): QuoteFieldErrors {
  const errors: QuoteFieldErrors = {};

  if (!hasFile && !inRange(f.description, 10, 4000)) {
    errors.description = 'Describe what you need printed, or attach a model file.';
  }
  if (!inRange(f.name, 2, 80)) errors.name = 'Enter your name.';
  if (!isPhone(normalisePhone(f.phone))) {
    errors.phone = 'Enter a 10-digit mobile number we can reach on WhatsApp.';
  }

  const quantity = Number(f.quantity);
  if (!Number.isInteger(quantity) || quantity < MIN_QUANTITY || quantity > MAX_QUANTITY) {
    errors.quantity = `Enter a whole number between ${MIN_QUANTITY} and ${MAX_QUANTITY}.`;
  }

  if (f.neededBy) {
    const when = new Date(f.neededBy);
    if (Number.isNaN(when.getTime())) errors.neededBy = 'That date does not look right.';
  }
  return errors;
}

/** `POST /api/v1/quotes` → `201 { "reference": "Q-0007" }`. */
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
