'use client';

import Link from 'next/link';
import { useCallback, useMemo, useState } from 'react';
import { Button, Input, buttonClasses } from '@/components/ui';
import { whatsappLink } from '@/lib/site';
import { normalisePhone } from '@/lib/validation';
import {
  COLOUR_ANY,
  FINISH_OPTIONS,
  MATERIAL_OPTIONS,
  MAX_QUANTITY,
  MIN_QUANTITY,
  
  formatBytes,
  validateQuote,
  type QuoteFieldErrors,
  type QuoteFields,
  type QuoteFinish,
  type QuoteMaterial,
} from '@/lib/quote';
import { createQuote } from '@/lib/api-client';
import type { ApiErrorBody } from '@/types';
import { ColourChoice } from './ColourChoice';
import { FilePicker } from './FilePicker';
import { OptionCards } from './OptionCards';

/*
 * ────────────────────────────────────────────────────────────────────────────
 * TODO(uploads): wire the presigned PUT once POST /api/v1/uploads/sign exists.
 *
 * This is the ONLY place the upload is missing. The flow, from
 * docs/STORAGE_AND_MEDIA.md, is:
 *
 *   1. POST /uploads/sign { filename, contentType, sizeBytes, purpose:'quote' }
 *      → { uploadUrl, key }
 *   2. PUT the bytes straight to uploadUrl (they never touch the Go API)
 *   3. pass `key` to createQuote() as `fileKey`
 *
 * Flip FILE_UPLOAD_ENABLED to true, add the two calls above `createQuote`
 * below, and delete the UploadComingNote component. Until then nothing is
 * faked: the picker validates the file on the device, the file name travels in
 * the description, and the customer is told plainly that the bytes have not
 * been sent.
 * ────────────────────────────────────────────────────────────────────────────
 */
const FILE_UPLOAD_ENABLED = false;

const EMPTY_FIELDS: QuoteFields = {
  description: '',
  material: 'unsure',
  colourName: COLOUR_ANY,
  finish: 'standard',
  quantity: '1',
  neededBy: '',
  name: '',
  phone: '',
};

/** Maps a field error back to the input it belongs to, for focus on submit. */
const FIELD_INPUT_ID: Record<keyof QuoteFields | 'file', string> = {
  description: 'cq-description',
  material: 'cq-material-unsure',
  colourName: 'cq-description',
  finish: 'cq-finish-standard',
  quantity: 'cq-quantity',
  neededBy: 'cq-needed-by',
  name: 'cq-name',
  phone: 'cq-phone',
  file: 'cq-description',
};

export function QuoteForm() {
  const [fields, setFields] = useState<QuoteFields>(EMPTY_FIELDS);
  const [modelFile, setModelFile] = useState<File | null>(null);
  const [modelError, setModelError] = useState<string | null>(null);
  const [photos, setPhotos] = useState<File[]>([]);
  const [photoError, setPhotoError] = useState<string | null>(null);
  const [errors, setErrors] = useState<QuoteFieldErrors>({});
  const [formError, setFormError] = useState<ApiErrorBody | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [reference, setReference] = useState<string | null>(null);

  const materialOptions = useMemo(
    () =>
      MATERIAL_OPTIONS.map((option) => ({
        value: option.value,
        title: option.name,
        body: option.blurb,
        detail: option.detail,
      })),
    [],
  );

  const finishOptions = useMemo(
    () =>
      FINISH_OPTIONS.map((option) => ({
        value: option.value,
        title: option.name,
        meta: `${option.layerMm} mm`,
        body: option.blurb,
      })),
    [],
  );

  const set = useCallback(
    (key: keyof QuoteFields) =>
      (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
        const value = e.target.value;
        setFields((prev) => ({ ...prev, [key]: value }));
        setErrors((prev) => (prev[key] ? { ...prev, [key]: undefined } : prev));
      },
    [],
  );

  const onModelChange = useCallback((file: File | null, error: string | null) => {
    setModelFile(file);
    setModelError(error);
  }, []);

  const onPhotosChange = useCallback((next: File[], error: string | null) => {
    setPhotos(next);
    setPhotoError(error);
  }, []);

  const onSubmit = useCallback(
    async (e: React.FormEvent) => {
      e.preventDefault();
      setFormError(null);

      /*
       * While uploads are off, an attached file cannot stand in for the
       * description: the server would receive no fileKey and reject an empty
       * body. So the description is required either way for now.
       */
      const fileCoversDescription = FILE_UPLOAD_ENABLED && modelFile !== null;
      const found = validateQuote(fields, fileCoversDescription);
      setErrors(found);
      const firstKey = Object.keys(found)[0] as keyof QuoteFieldErrors | undefined;
      if (firstKey) {
        document.getElementById(FIELD_INPUT_ID[firstKey])?.focus();
        return;
      }

      /*
       * The file name travels in the description so the quote screen knows a
       * file exists and we know to ask for it. Nothing claims it was uploaded.
       */
      const extras: string[] = [];
      if (modelFile) {
        extras.push(
          `Model file ready to send: ${modelFile.name} (${formatBytes(modelFile.size)}).`,
        );
      }
      if (photos.length > 0) {
        extras.push(
          `${photos.length} reference ${photos.length === 1 ? 'photo' : 'photos'} ready to send: ${photos
            .map((photo) => photo.name)
            .join(', ')}.`,
        );
      }

      setSubmitting(true);
      const result = await createQuote({
        name: fields.name.trim(),
        phone: normalisePhone(fields.phone),
        description: [fields.description.trim(), ...extras].filter(Boolean).join('\n\n'),
        material: fields.material,
        colourName: fields.colourName === COLOUR_ANY ? undefined : fields.colourName,
        finish: fields.finish,
        quantity: Number(fields.quantity),
        neededBy: fields.neededBy || undefined,
        // fileKey is deliberately absent — see the TODO at the top of this file.
      });
      setSubmitting(false);

      if (!result.ok) {
        if (result.error.fields) {
          /*
           * A server field key that has no input on this page (fileKey, say)
           * must not vanish: it is promoted to the banner above the button
           * rather than attached to a field nobody can see.
           */
          const mapped: QuoteFieldErrors = {};
          const orphaned: string[] = [];
          for (const [key, message] of Object.entries(result.error.fields)) {
            if (key in EMPTY_FIELDS) mapped[key as keyof QuoteFields] = message;
            else orphaned.push(message);
          }
          setErrors(mapped);
          const unattached = orphaned[0];
          setFormError(
            unattached || Object.keys(mapped).length === 0
              ? { code: result.error.code, message: unattached ?? result.error.message }
              : result.error,
          );
          return;
        }
        setFormError(result.error);
        return;
      }
      setReference(result.data.reference);
    },
    [fields, modelFile, photos],
  );

  if (reference) return <QuoteSent reference={reference} hadFile={modelFile !== null || photos.length > 0} />;

  return (
    <form onSubmit={onSubmit} noValidate className="grid gap-8">
      <Step
        n="01"
        title="What needs printing"
        body="A file if you have one, a description if you do not. One is enough; both is better."
      >
        <FilePicker
          modelFile={modelFile}
          onModelChange={onModelChange}
          modelError={modelError}
          photos={photos}
          onPhotosChange={onPhotosChange}
          photoError={photoError}
        />

        {!FILE_UPLOAD_ENABLED && (modelFile || photos.length > 0) ? <UploadComingNote /> : null}

        <div className="mt-6 flex flex-col gap-2">
          <label
            htmlFor="cq-description"
            className="font-mono text-2xs font-bold uppercase tracking-[0.1em] text-muted"
          >
            Describe it
          </label>
          <textarea
            id="cq-description"
            value={fields.description}
            onChange={set('description')}
            rows={5}
            aria-describedby="cq-description-hint"
            aria-invalid={errors.description ? true : undefined}
            className={`w-full rounded border bg-panel px-3 py-2 text-sm leading-relaxed text-bone placeholder:text-dim outline-none focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent ${
              errors.description ? 'border-second' : 'border-line-2'
            }`}
            placeholder="The knob on my washing machine snapped. It is about 40 mm across with a D-shaped hole in the middle. I have photos of it next to a ruler."
          />
          <p id="cq-description-hint" className="text-xs leading-relaxed text-muted">
            What the object is, roughly how big, and what it has to do. If it replaces a broken
            part, the measurement that has to fit matters more than the rest.
          </p>
          {errors.description ? (
            <p role="alert" className="font-mono text-xs text-second">
              {errors.description}
            </p>
          ) : null}
        </div>
      </Step>

      <Step
        n="02"
        title="How it should be made"
        body="If you are not sure, leave it on “Not sure, advise me” — that is the honest answer and it costs nothing."
      >
        <div className="grid gap-7">
          <OptionCards
            name="cq-material"
            legend="Material"
            options={materialOptions}
            value={fields.material}
            onChange={(value) =>
              setFields((prev) => ({ ...prev, material: value as QuoteMaterial }))
            }
          />

          <ColourChoice
            value={fields.colourName}
            onChange={(colourName) => setFields((prev) => ({ ...prev, colourName }))}
          />

          <OptionCards
            name="cq-finish"
            legend="Finish"
            hint="Layer height. Finer layers look smoother and take longer on the machine."
            options={finishOptions}
            value={fields.finish}
            onChange={(value) => setFields((prev) => ({ ...prev, finish: value as QuoteFinish }))}
            className="sm:grid-cols-3"
          />
        </div>
      </Step>

      <Step
        n="03"
        title="How many, and where to reply"
        body="We answer on WhatsApp, usually the same day. No account, no password."
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <Input
            id="cq-quantity"
            label="How many"
            value={fields.quantity}
            onChange={set('quantity')}
            type="number"
            inputMode="numeric"
            min={MIN_QUANTITY}
            max={MAX_QUANTITY}
            step={1}
            hint="Repeats of the same object cost less each."
            error={errors.quantity}
          />
          <Input
            id="cq-needed-by"
            label="Needed by (optional)"
            value={fields.neededBy}
            onChange={set('neededBy')}
            type="date"
            hint="If there is a date it has to beat, tell us now rather than later."
            error={errors.neededBy}
          />
          <Input
            id="cq-name"
            label="Your name"
            value={fields.name}
            onChange={set('name')}
            autoComplete="name"
            error={errors.name}
          />
          <Input
            id="cq-phone"
            label="WhatsApp number"
            value={fields.phone}
            onChange={set('phone')}
            inputMode="tel"
            autoComplete="tel"
            placeholder="9876543210"
            hint="The quote comes back here."
            error={errors.phone}
          />
        </div>
      </Step>

      {formError && !formError.fields ? (
        <p role="alert" className="rounded border border-line bg-panel px-4 py-3 text-sm text-bone">
          {formError.message}
        </p>
      ) : null}

      <div className="grid gap-3">
        <Button type="submit" variant="primary" size="lg" block disabled={submitting}>
          {submitting ? 'SENDING…' : 'GET A QUOTE'}
        </Button>
        <p className="text-sm leading-relaxed text-muted">
          No payment is taken until you have seen the price and said yes. Sending this costs
          nothing and commits you to nothing.
        </p>
      </div>
    </form>
  );
}

/** A numbered step. A fieldset, so the legend names the group for a screen reader. */
function Step({
  n,
  title,
  body,
  children,
}: {
  n: string;
  title: string;
  body: string;
  children: React.ReactNode;
}) {
  return (
    <fieldset className="rounded-lg border border-line bg-band p-5 md:p-6">
      <legend className="px-2">
        <span className="font-mono text-2xs font-bold uppercase tracking-[0.18em] text-accent">
          Step {n}
        </span>
      </legend>
      <h2 className="text-xl font-bold text-bone md:text-2xl">{title}</h2>
      <p className="mt-2 max-w-[60ch] text-sm leading-relaxed text-muted">{body}</p>
      <div className="mt-6">{children}</div>
    </fieldset>
  );
}

/** Shown only while FILE_UPLOAD_ENABLED is false and a file has been picked. */
function UploadComingNote() {
  return (
    <p className="mt-5 rounded border border-line border-l-2 border-l-second bg-panel px-4 py-3 text-sm leading-relaxed text-muted">
      <span className="mb-1 block font-mono text-2xs font-bold uppercase tracking-[0.1em] text-second">
        File upload is not live yet
      </span>
      Your file has been checked here on your device, but it is not sent with this form — that part
      of the site is still being built. We will put the file name in your request and ask you for
      the file itself on WhatsApp. Nothing leaves this page.
    </p>
  );
}

function QuoteSent({ reference, hadFile }: { reference: string; hadFile: boolean }) {
  const wa = whatsappLink(`Hi, this is about quote ${reference}.`);

  return (
    <div className="rounded-lg border border-line bg-panel p-6 md:p-8">
      <p className="font-mono text-xs tracking-widest text-accent">{'// QUOTE REQUESTED'}</p>
      <h2 className="mt-5 text-2xl font-bold text-bone md:text-3xl">That is with us.</h2>
      <p className="mt-5 flex flex-wrap items-baseline gap-3">
        <span className="font-mono text-[10px] tracking-widest text-dim">REFERENCE</span>
        <span className="font-mono text-2xl font-bold tracking-wide text-bone">{reference}</span>
      </p>
      <p className="mt-6 max-w-[56ch] leading-relaxed text-muted">
        One of us reads it, works out the material and the printer time, and sends a price on
        WhatsApp — usually the same day, and at worst the next working day. Nothing is printed and
        nothing is charged until you approve that price.
      </p>
      {hadFile ? (
        <p className="mt-4 max-w-[56ch] text-sm leading-relaxed text-muted">
          Keep your file and photos to hand: we will ask for them in that first message, because
          the upload on this page is not live yet.
        </p>
      ) : null}
      <div className="mt-8 flex flex-wrap gap-3">
        {wa ? (
          <a href={wa} rel="noopener noreferrer" className={buttonClasses('primary')}>
            Send the file on WhatsApp
          </a>
        ) : null}
        <Link href="/shop" className={buttonClasses('ghost')}>
          Look around the shop
        </Link>
      </div>
    </div>
  );
}
