'use client';

import { useCallback, useId, useState } from 'react';
import { cn } from '@/lib/cn';
import {
  IMAGE_EXTENSIONS,
  MAX_MODEL_BYTES,
  MAX_REFERENCE_IMAGES,
  MODEL_EXTENSIONS,
  checkModelFile,
  checkReferenceImage,
  formatBytes,
} from '@/lib/quote';
import { Button } from '@/components/ui';

export interface FilePickerProps {
  modelFile: File | null;
  /** The error is handed up with the file so one place owns both. */
  onModelChange: (file: File | null, error: string | null) => void;
  modelError: string | null;

  photos: readonly File[];
  onPhotosChange: (photos: File[], error: string | null) => void;
  photoError: string | null;
}

const MODEL_ACCEPT = MODEL_EXTENSIONS.join(',');
const IMAGE_ACCEPT = IMAGE_EXTENSIONS.join(',');

/**
 * A file is never required. Most people arrive with a broken knob and a photo
 * of it, not an STL, so the drop zone and the description box are alternatives
 * of equal standing — the zone says so, and nothing here blocks a submit.
 */
export function FilePicker({
  modelFile,
  onModelChange,
  modelError,
  photos,
  onPhotosChange,
  photoError,
}: FilePickerProps) {
  const modelInputId = `${useId()}-model`;
  const photoInputId = `${useId()}-photos`;
  const [dragging, setDragging] = useState(false);

  const takeModel = useCallback(
    (file: File | undefined) => {
      if (!file) return;
      const problem = checkModelFile({ name: file.name, size: file.size });
      onModelChange(problem ? null : file, problem);
    },
    [onModelChange],
  );

  const takePhotos = useCallback(
    (incoming: FileList | null) => {
      if (!incoming || incoming.length === 0) return;
      const kept: File[] = [...photos];
      let problem: string | null = null;

      for (const file of Array.from(incoming)) {
        if (kept.length >= MAX_REFERENCE_IMAGES) {
          problem = `Up to ${MAX_REFERENCE_IMAGES} photos. The rest can come on WhatsApp.`;
          break;
        }
        const check = checkReferenceImage({ name: file.name, size: file.size });
        if (check) {
          problem = check;
          continue;
        }
        kept.push(file);
      }
      onPhotosChange(kept, problem);
    },
    [onPhotosChange, photos],
  );

  return (
    <div className="grid gap-5">
      <label
        htmlFor={modelInputId}
        onDragEnter={(e) => {
          e.preventDefault();
          setDragging(true);
        }}
        onDragOver={(e) => {
          e.preventDefault();
          setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragging(false);
          takeModel(e.dataTransfer.files[0]);
        }}
        className={cn(
          'flex cursor-pointer flex-col items-center justify-center rounded-lg border border-dashed px-6 py-10 text-center transition-[border-color,background-color]',
          dragging ? 'border-accent bg-panel-2' : 'border-line-2 bg-panel hover:border-accent',
          modelError && 'border-second',
        )}
      >
        <input
          id={modelInputId}
          type="file"
          accept={MODEL_ACCEPT}
          className="peer sr-only"
          onChange={(e) => takeModel(e.target.files?.[0])}
          aria-describedby={`${modelInputId}-rules`}
        />
        <span className="font-mono text-sm font-bold uppercase tracking-[0.1em] text-bone peer-focus-visible:underline">
          {modelFile ? 'Change the file' : 'Drop a model file, or choose one'}
        </span>
        <span id={`${modelInputId}-rules`} className="mt-2 font-mono text-2xs uppercase text-dim">
          {MODEL_EXTENSIONS.join(' · ')} · up to {formatBytes(MAX_MODEL_BYTES)}
        </span>
        <span className="mt-4 max-w-[46ch] text-sm leading-relaxed text-muted">
          No file? That is the normal case. Skip this and describe the object below instead — a
          sentence and a photo is enough to quote from.
        </span>
      </label>

      {modelFile ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded border border-line bg-panel px-4 py-3">
          <span className="min-w-0">
            <span className="block truncate font-mono text-sm text-bone">{modelFile.name}</span>
            <span className="block font-mono text-2xs uppercase text-dim">
              {formatBytes(modelFile.size)} · checked on this device
            </span>
          </span>
          <Button variant="quiet" onClick={() => onModelChange(null, null)}>
            Remove
          </Button>
        </div>
      ) : null}

      {modelError ? (
        <p role="alert" className="font-mono text-xs leading-relaxed text-second">
          {modelError}
        </p>
      ) : null}

      <div className="grid gap-3">
        <label
          htmlFor={photoInputId}
          className="inline-flex min-h-tap w-fit cursor-pointer items-center rounded border border-line-2 px-4 font-mono text-xs font-bold uppercase tracking-[0.1em] text-bone hover:border-accent hover:text-accent"
        >
          <input
            id={photoInputId}
            type="file"
            accept={IMAGE_ACCEPT}
            multiple
            className="sr-only"
            onChange={(e) => {
              takePhotos(e.target.files);
              e.target.value = '';
            }}
          />
          Add reference photos
        </label>
        <p className="text-xs leading-relaxed text-dim">
          Optional. A photo of the broken part, something next to it for scale, and the side that
          has to fit. Up to {MAX_REFERENCE_IMAGES}.
        </p>

        {photos.length > 0 ? (
          <ul className="grid gap-2">
            {photos.map((photo, index) => (
              <li
                key={`${photo.name}-${photo.size}-${index}`}
                className="flex flex-wrap items-center justify-between gap-3 rounded border border-line bg-panel px-4 py-2"
              >
                <span className="min-w-0 truncate font-mono text-xs text-muted">
                  {photo.name} · {formatBytes(photo.size)}
                </span>
                <Button
                  variant="quiet"
                  aria-label={`Remove ${photo.name}`}
                  onClick={() =>
                    onPhotosChange(
                      photos.filter((_, i) => i !== index),
                      null,
                    )
                  }
                >
                  Remove
                </Button>
              </li>
            ))}
          </ul>
        ) : null}

        {photoError ? (
          <p role="alert" className="font-mono text-xs leading-relaxed text-second">
            {photoError}
          </p>
        ) : null}
      </div>
    </div>
  );
}
