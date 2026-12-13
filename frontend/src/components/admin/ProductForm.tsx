/**
 * The product form, shared by /admin/products/new and /admin/products/[id].
 *
 * The spec fields are the point of this shop, so they are first-class inputs
 * rather than a key/value blob: material, layer height, weight, print time,
 * dimensions, heat limit, lead time. Colour variants and media rows are
 * repeatable, and the API replaces each collection wholesale when supplied.
 *
 * Numbers live in state as strings so a half-typed "0." is not destroyed, and
 * are parsed once, on submit.
 */

'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import { Button, Input, Select } from '@/components/ui';
import { ImageUploadButton } from './ImageUploadButton';
import { formatPaise } from '@/lib/money';
import { listCategories } from '@/lib/admin-api';
import type { AdminProduct, MediaWrite, ProductWrite, VariantWrite } from '@/types/admin';
import type { ApiErrorBody, Category, Material, MediaKind, ProductStatus } from '@/types';
import { Notice, Panel } from './Chrome';
import { Checkbox, PaiseField, Textarea, paiseToRupeeInput, rupeesToPaise } from './Field';
import { ConfirmButton } from './ConfirmButton';
import { formatMinutes, slugify } from './order-state';

const MATERIALS: readonly Material[] = ['PLA+', 'PETG', 'TPU'];
const STATUSES: readonly ProductStatus[] = ['draft', 'active', 'archived'];
const MEDIA_KINDS: readonly MediaKind[] = ['plain', 'in_use', 'in_hand', 'scale', 'macro'];

interface VariantRow {
  key: string;
  id?: string;
  colourName: string;
  colourHex: string;
  deltaRupees: string;
  isAvailable: boolean;
}

interface MediaRow {
  key: string;
  id?: string;
  url: string;
  alt: string;
  kind: MediaKind;
  /** Set by an upload; kept from the server for images that already exist. */
  width?: number;
  height?: number;
}

interface FormState {
  name: string;
  slug: string;
  categoryId: string;
  description: string;
  material: Material;
  layerHeightMm: string;
  weightG: string;
  printTimeMinutes: string;
  dimensionsMm: string;
  heatLimitC: string;
  priceRupees: string;
  compareAtRupees: string;
  leadTimeDays: string;
  isMadeToOrder: boolean;
  status: ProductStatus;
  position: string;
  variants: VariantRow[];
  media: MediaRow[];
}

let rowCounter = 0;
function nextKey(prefix: string): string {
  rowCounter += 1;
  return `${prefix}-${rowCounter}`;
}

function emptyVariant(): VariantRow {
  return {
    key: nextKey('v'),
    colourName: '',
    colourHex: '#E8E8E3',
    deltaRupees: '0',
    isAvailable: true,
  };
}

function emptyMedia(): MediaRow {
  return { key: nextKey('m'), url: '', alt: '', kind: 'plain' };
}

function blankForm(): FormState {
  return {
    name: '',
    slug: '',
    categoryId: '',
    description: '',
    material: 'PLA+',
    layerHeightMm: '0.2',
    weightG: '',
    printTimeMinutes: '',
    dimensionsMm: '',
    heatLimitC: '',
    priceRupees: '',
    compareAtRupees: '',
    leadTimeDays: '4',
    isMadeToOrder: true,
    status: 'draft',
    position: '0',
    variants: [emptyVariant()],
    media: [],
  };
}

function fromProduct(product: AdminProduct): FormState {
  return {
    name: product.name,
    slug: product.slug,
    categoryId: product.categoryId ?? '',
    description: product.description ?? '',
    material: product.material,
    layerHeightMm: String(product.layerHeightMm ?? ''),
    weightG: String(product.weightG ?? ''),
    printTimeMinutes: String(product.printTimeMinutes ?? ''),
    dimensionsMm: product.dimensionsMm ?? '',
    heatLimitC: product.heatLimitC === null || product.heatLimitC === undefined ? '' : String(product.heatLimitC),
    priceRupees: paiseToRupeeInput(product.pricePaise),
    compareAtRupees: paiseToRupeeInput(product.compareAtPaise),
    leadTimeDays: String(product.leadTimeDays ?? ''),
    isMadeToOrder: product.isMadeToOrder,
    status: product.status,
    position: String(product.position ?? 0),
    variants:
      product.variants.length > 0
        ? product.variants.map((variant) => ({
            key: nextKey('v'),
            id: variant.id,
            colourName: variant.colourName,
            colourHex: variant.colourHex,
            deltaRupees: paiseToRupeeInput(variant.priceDeltaPaise ?? 0),
            isAvailable: variant.isAvailable,
          }))
        : [emptyVariant()],
    media: (product.media ?? []).map((media) => ({
      key: nextKey('m'),
      id: media.id,
      url: media.url,
      alt: media.alt,
      kind: media.kind,
      ...(media.width ? { width: media.width } : {}),
      ...(media.height ? { height: media.height } : {}),
    })),
  };
}

function toInt(value: string): number | null {
  const text = value.trim();
  if (text === '' || !/^-?\d+$/.test(text)) return null;
  const n = Number.parseInt(text, 10);
  return Number.isFinite(n) ? n : null;
}

function toDecimal(value: string): number | null {
  const text = value.trim();
  if (text === '' || !/^\d*(\.\d+)?$/.test(text)) return null;
  const n = Number.parseFloat(text);
  return Number.isFinite(n) ? n : null;
}

export interface ProductFormProps {
  /** Omitted when creating. */
  product?: AdminProduct;
  submitLabel: string;
  onSubmit: (body: ProductWrite) => Promise<{ ok: boolean; error?: ApiErrorBody }>;
  /** Rendered beside the submit button: delete, restore, cancel. */
  extraActions?: React.ReactNode;
}

export function ProductForm({ product, submitLabel, onSubmit, extraActions }: ProductFormProps) {
  const [form, setForm] = useState<FormState>(() =>
    product ? fromProduct(product) : blankForm(),
  );
  const [slugTouched, setSlugTouched] = useState(Boolean(product));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [serverFields, setServerFields] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [done, setDone] = useState<string | null>(null);

  const [categories, setCategories] = useState<Category[] | null>(null);
  const [categoryError, setCategoryError] = useState<ApiErrorBody | null>(null);

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      const result = await listCategories();
      if (cancelled) return;
      if (result.ok) setCategories(result.data);
      else setCategoryError(result.error);
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const set = useCallback(<K extends keyof FormState>(key: K, value: FormState[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
    setErrors((prev) => (prev[key as string] ? { ...prev, [key as string]: '' } : prev));
  }, []);

  /** The slug tracks the name until someone edits it by hand. */
  const onName = useCallback(
    (value: string) => {
      setForm((prev) => ({
        ...prev,
        name: value,
        slug: slugTouched ? prev.slug : slugify(value),
      }));
    },
    [slugTouched],
  );

  const categoryOptions = useMemo(
    () => [
      { value: '', label: categories === null ? 'Loading…' : 'No category' },
      ...(categories ?? []).map((category) => ({ value: category.id, label: category.name })),
    ],
    [categories],
  );

  const printTimeHint = useMemo(() => {
    const minutes = toInt(form.printTimeMinutes);
    return minutes === null ? 'Whole minutes.' : `${formatMinutes(minutes)} on the plate.`;
  }, [form.printTimeMinutes]);

  function validate(): Record<string, string> {
    const found: Record<string, string> = {};
    if (form.name.trim().length < 2) found.name = 'At least two characters.';
    if (!/^[a-z0-9]+(-[a-z0-9]+)*$/.test(form.slug.trim())) {
      found.slug = 'Lowercase letters, numbers and hyphens.';
    }
    if (toDecimal(form.layerHeightMm) === null) found.layerHeightMm = 'A number, in mm.';
    if (toInt(form.weightG) === null) found.weightG = 'Whole grams.';
    if (toInt(form.printTimeMinutes) === null) found.printTimeMinutes = 'Whole minutes.';
    if (form.dimensionsMm.trim() === '') found.dimensionsMm = 'Width × depth × height.';
    if (form.heatLimitC.trim() !== '' && toInt(form.heatLimitC) === null) {
      found.heatLimitC = 'Whole degrees, or leave it blank.';
    }
    const price = rupeesToPaise(form.priceRupees);
    if (price === null || price <= 0) found.priceRupees = 'A price in rupees.';
    if (form.compareAtRupees.trim() !== '' && rupeesToPaise(form.compareAtRupees) === null) {
      found.compareAtRupees = 'Rupees, or leave it blank.';
    }
    if (toInt(form.leadTimeDays) === null) found.leadTimeDays = 'Whole days.';
    if (toInt(form.position) === null) found.position = 'A whole number.';

    const usable = form.variants.filter((v) => v.colourName.trim() !== '');
    if (usable.length === 0) found.variants = 'At least one colour variant.';
    for (const variant of form.variants) {
      if (variant.colourName.trim() === '') continue;
      if (!/^#[0-9a-fA-F]{6}$/.test(variant.colourHex.trim())) {
        found.variants = 'Every colour needs a six-digit hex, like #E8E8E3.';
      }
    }
    for (const row of form.media) {
      if (row.url.trim() === '') continue;
      if (row.alt.trim() === '') found.media = 'Every image needs alt text.';
    }
    return found;
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setDone(null);
    setServerFields({});

    const found = validate();
    setErrors(found);
    if (Object.keys(found).length > 0) {
      const first = Object.keys(found)[0];
      if (first) document.getElementById(`p-${first}`)?.focus();
      return;
    }

    /*
     * The rupee → paise boundary. Everything below this line is integer paise,
     * and nothing downstream divides by 100 again.
     */
    const pricePaise = rupeesToPaise(form.priceRupees) ?? 0;
    const compareAtPaise =
      form.compareAtRupees.trim() === '' ? null : rupeesToPaise(form.compareAtRupees);

    const variants: VariantWrite[] = form.variants
      .filter((variant) => variant.colourName.trim() !== '')
      .map((variant, index) => ({
        ...(variant.id ? { id: variant.id } : {}),
        colourName: variant.colourName.trim(),
        colourHex: variant.colourHex.trim().toUpperCase(),
        priceDeltaPaise: rupeesToPaise(variant.deltaRupees) ?? 0,
        isAvailable: variant.isAvailable,
        position: index,
      }));

    const media: MediaWrite[] = form.media
      .filter((row) => row.url.trim() !== '')
      .map((row, index) => ({
        ...(row.id ? { id: row.id } : {}),
        url: row.url.trim(),
        alt: row.alt.trim(),
        kind: row.kind,
        ...(row.width ? { width: row.width } : {}),
        ...(row.height ? { height: row.height } : {}),
        position: index,
      }));

    const body: ProductWrite = {
      name: form.name.trim(),
      slug: form.slug.trim(),
      categoryId: form.categoryId === '' ? null : form.categoryId,
      description: form.description.trim(),
      material: form.material,
      layerHeightMm: toDecimal(form.layerHeightMm) ?? 0,
      weightG: toInt(form.weightG) ?? 0,
      printTimeMinutes: toInt(form.printTimeMinutes) ?? 0,
      dimensionsMm: form.dimensionsMm.trim(),
      heatLimitC: form.heatLimitC.trim() === '' ? null : toInt(form.heatLimitC),
      pricePaise,
      compareAtPaise,
      leadTimeDays: toInt(form.leadTimeDays) ?? 0,
      isMadeToOrder: form.isMadeToOrder,
      status: form.status,
      position: toInt(form.position) ?? 0,
      variants,
      media,
    };

    setSaving(true);
    const result = await onSubmit(body);
    setSaving(false);

    if (result.ok) {
      setDone('Saved.');
      return;
    }
    if (result.error) {
      setError(result.error);
      if (result.error.fields) {
        /* Server keys look like variants.0.colourHex. Those that match a form
         * key land under their own input; the rest are listed verbatim, so a
         * 422 can never be invisible. */
        setErrors((prev) => ({ ...prev, ...result.error?.fields }));
        setServerFields(result.error.fields);
      }
    }
  }

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-4">
      {error ? (
        <Notice tone="bad">
          {error.code === 'CONFLICT'
            ? `${error.message} That slug belongs to another live product.`
            : error.message}
        </Notice>
      ) : null}
      {done ? <Notice tone="ok">{done}</Notice> : null}
      {Object.keys(serverFields).length > 0 ? (
        <ul className="rounded border border-second px-3 py-2">
          {Object.entries(serverFields).map(([field, message]) => (
            <li key={field} className="font-mono text-xs text-second">
              {field}: {message}
            </li>
          ))}
        </ul>
      ) : null}
      {categoryError ? (
        <Notice tone="warn">
          Categories did not load ({categoryError.code}). You can still save without one.
        </Notice>
      ) : null}

      <Panel title="The object">
        <div className="grid gap-4 sm:grid-cols-2">
          <Input
            id="p-name"
            label="Name"
            value={form.name}
            error={errors.name}
            onChange={(e) => onName(e.target.value)}
          />
          <Input
            id="p-slug"
            label="Slug"
            value={form.slug}
            hint="Fills itself from the name until you edit it."
            error={errors.slug}
            onChange={(e) => {
              setSlugTouched(true);
              set('slug', e.target.value);
            }}
          />
          <Select
            id="p-categoryId"
            label="Category"
            value={form.categoryId}
            options={categoryOptions}
            onChange={(e) => set('categoryId', e.target.value)}
          />
          <Select
            id="p-status"
            label="Status"
            value={form.status}
            options={STATUSES.map((s) => ({ value: s, label: s }))}
            onChange={(e) => set('status', e.target.value as ProductStatus)}
          />
          <div className="sm:col-span-2">
            <Textarea
              id="p-description"
              label="Description"
              rows={4}
              value={form.description}
              onChange={(e) => set('description', e.target.value)}
            />
          </div>
        </div>
      </Panel>

      <Panel title="Specs" description="The spec line is the selling point. Fill all of it.">
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <Select
            id="p-material"
            label="Material"
            value={form.material}
            options={MATERIALS.map((m) => ({ value: m, label: m }))}
            onChange={(e) => set('material', e.target.value as Material)}
          />
          <Input
            id="p-layerHeightMm"
            label="Layer height (mm)"
            inputMode="decimal"
            value={form.layerHeightMm}
            error={errors.layerHeightMm}
            onChange={(e) => set('layerHeightMm', e.target.value)}
          />
          <Input
            id="p-weightG"
            label="Weight (g)"
            inputMode="numeric"
            value={form.weightG}
            error={errors.weightG}
            onChange={(e) => set('weightG', e.target.value)}
          />
          <Input
            id="p-printTimeMinutes"
            label="Print time (minutes)"
            inputMode="numeric"
            hint={printTimeHint}
            value={form.printTimeMinutes}
            error={errors.printTimeMinutes}
            onChange={(e) => set('printTimeMinutes', e.target.value)}
          />
          <Input
            id="p-dimensionsMm"
            label="Dimensions (mm)"
            placeholder="80 × 80 × 95"
            value={form.dimensionsMm}
            error={errors.dimensionsMm}
            onChange={(e) => set('dimensionsMm', e.target.value)}
          />
          <Input
            id="p-heatLimitC"
            label="Heat limit (°C)"
            inputMode="numeric"
            hint="Where the part starts to soften. Blank if untested."
            value={form.heatLimitC}
            error={errors.heatLimitC}
            onChange={(e) => set('heatLimitC', e.target.value)}
          />
          <Input
            id="p-leadTimeDays"
            label="Lead time (days)"
            inputMode="numeric"
            value={form.leadTimeDays}
            error={errors.leadTimeDays}
            onChange={(e) => set('leadTimeDays', e.target.value)}
          />
          <Input
            id="p-position"
            label="Position"
            inputMode="numeric"
            hint="Lower sorts first."
            value={form.position}
            error={errors.position}
            onChange={(e) => set('position', e.target.value)}
          />
          <Checkbox
            id="p-isMadeToOrder"
            label="Made to order"
            checked={form.isMadeToOrder}
            onChange={(next) => set('isMadeToOrder', next)}
            hint="Printed after the order, not held in stock."
          />
        </div>
      </Panel>

      <Panel title="Price" description="Typed in rupees, stored in paise.">
        <div className="grid gap-4 sm:grid-cols-2">
          <PaiseField
            id="p-priceRupees"
            label="Price"
            value={form.priceRupees}
            error={errors.priceRupees}
            onChange={(next) => set('priceRupees', next)}
          />
          <PaiseField
            id="p-compareAtRupees"
            label="Compare at"
            placeholder="blank for no offer"
            value={form.compareAtRupees}
            error={errors.compareAtRupees}
            onChange={(next) => set('compareAtRupees', next)}
          />
        </div>
      </Panel>

      <Panel
        title="Colour variants"
        description="One card, several swatches. Unavailable colours stay listed, never hidden."
        actions={
          <Button
            variant="ghost"
            onClick={() => set('variants', [...form.variants, emptyVariant()])}
          >
            Add colour
          </Button>
        }
      >
        {errors.variants ? (
          <p className="mb-3 font-mono text-xs text-second">{errors.variants}</p>
        ) : null}
        <ul className="flex flex-col gap-4">
          {form.variants.map((variant, index) => (
            <li key={variant.key} className="rounded border border-line bg-panel-2 p-3">
              <div className="grid gap-3 sm:grid-cols-[1fr_1fr_1fr_auto]">
                <Input
                  id={`p-variant-name-${variant.key}`}
                  label={`Colour ${index + 1}`}
                  value={variant.colourName}
                  placeholder="Bone"
                  onChange={(e) => {
                    const value = e.target.value;
                    set(
                      'variants',
                      form.variants.map((row) =>
                        row.key === variant.key ? { ...row, colourName: value } : row,
                      ),
                    );
                  }}
                />
                <Input
                  id={`p-variant-hex-${variant.key}`}
                  label="Hex"
                  value={variant.colourHex}
                  placeholder="#E8E8E3"
                  onChange={(e) => {
                    const value = e.target.value;
                    set(
                      'variants',
                      form.variants.map((row) =>
                        row.key === variant.key ? { ...row, colourHex: value } : row,
                      ),
                    );
                  }}
                />
                <PaiseField
                  id={`p-variant-delta-${variant.key}`}
                  label="Price delta"
                  placeholder="0"
                  value={variant.deltaRupees}
                  onChange={(next) =>
                    set(
                      'variants',
                      form.variants.map((row) =>
                        row.key === variant.key ? { ...row, deltaRupees: next } : row,
                      ),
                    )
                  }
                />
                <div className="flex flex-col justify-between gap-2">
                  <span
                    aria-hidden="true"
                    className="h-10 w-10 rounded border border-line-2"
                    style={{ backgroundColor: variant.colourHex }}
                  />
                </div>
              </div>
              <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
                <Checkbox
                  id={`p-variant-available-${variant.key}`}
                  label="Available"
                  checked={variant.isAvailable}
                  onChange={(next) =>
                    set(
                      'variants',
                      form.variants.map((row) =>
                        row.key === variant.key ? { ...row, isAvailable: next } : row,
                      ),
                    )
                  }
                />
                <ConfirmButton
                  label="Remove colour"
                  confirmLabel="Remove"
                  question="Drop this colour?"
                  variant="quiet"
                  onConfirm={() =>
                    set(
                      'variants',
                      form.variants.filter((row) => row.key !== variant.key),
                    )
                  }
                />
              </div>
            </li>
          ))}
        </ul>
      </Panel>

      <Panel
        title="Media"
        description="Four photos per object beats four more objects: plain, in use, in hand, scale."
        actions={
          <Button variant="ghost" onClick={() => set('media', [...form.media, emptyMedia()])}>
            Add image
          </Button>
        }
      >
        {errors.media ? <p className="mb-3 font-mono text-xs text-second">{errors.media}</p> : null}
        {form.media.length === 0 ? (
          <p className="font-mono text-xs uppercase tracking-[0.1em] text-dim">
            No images yet. The card falls back to a placeholder slot.
          </p>
        ) : (
          <ul className="flex flex-col gap-4">
            {form.media.map((row, index) => (
              <li key={row.key} className="rounded border border-line bg-panel-2 p-3">
                <div className="grid gap-3 sm:grid-cols-[2fr_2fr_1fr]">
                  <Input
                    id={`p-media-url-${row.key}`}
                    label={`Image ${index + 1} URL`}
                    value={row.url}
                    placeholder="https://…"
                    onChange={(e) => {
                      const value = e.target.value;
                      set(
                        'media',
                        form.media.map((m) => (m.key === row.key ? { ...m, url: value } : m)),
                      );
                    }}
                  />
                  <Input
                    id={`p-media-alt-${row.key}`}
                    label="Alt text"
                    value={row.alt}
                    placeholder="Desk pen cup, bone"
                    onChange={(e) => {
                      const value = e.target.value;
                      set(
                        'media',
                        form.media.map((m) => (m.key === row.key ? { ...m, alt: value } : m)),
                      );
                    }}
                  />
                  <Select
                    id={`p-media-kind-${row.key}`}
                    label="Kind"
                    value={row.kind}
                    options={MEDIA_KINDS.map((kind) => ({ value: kind, label: kind }))}
                    onChange={(e) => {
                      const value = e.target.value as MediaKind;
                      set(
                        'media',
                        form.media.map((m) => (m.key === row.key ? { ...m, kind: value } : m)),
                      );
                    }}
                  />
                </div>
                <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
                  <ImageUploadButton
                    label={row.url ? 'Replace photo' : 'Upload photo'}
                    onUploaded={(img) =>
                      set(
                        'media',
                        form.media.map((m) =>
                          m.key === row.key
                            ? {
                                ...m,
                                url: img.url,
                                width: img.width ?? undefined,
                                height: img.height ?? undefined,
                              }
                            : m,
                        ),
                      )
                    }
                  />
                  <ConfirmButton
                    label="Remove image"
                    confirmLabel="Remove"
                    question="Drop this image?"
                    variant="quiet"
                    onConfirm={() =>
                      set(
                        'media',
                        form.media.filter((m) => m.key !== row.key),
                      )
                    }
                  />
                </div>
              </li>
            ))}
          </ul>
        )}
      </Panel>

      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" variant="primary" size="lg" disabled={saving}>
          {saving ? 'Saving…' : submitLabel}
        </Button>
        {extraActions}
        <span className="font-mono text-2xs uppercase tracking-[0.1em] text-dim">
          {rupeesToPaise(form.priceRupees) === null
            ? 'No price yet'
            : `Customer sees ${formatPaise(rupeesToPaise(form.priceRupees) ?? 0)}`}
        </span>
      </div>
    </form>
  );
}
