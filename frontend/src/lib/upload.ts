/**
 * Browser-side half of the upload flow (see docs/STORAGE_AND_MEDIA.md).
 *
 *   1. ask the API to sign   -> { uploadUrl, headers, key, publicUrl? }
 *   2. PUT the bytes to uploadUrl   (they go straight to R2, never to our API)
 *   3. keep the `key` (or `publicUrl`) and send it with the form
 *
 * Nothing here throws. Every function returns a result so a failed upload is a
 * sentence on the page, not an unhandled rejection.
 */

export interface SignedUpload {
  uploadUrl: string;
  method: 'PUT';
  /** Headers the PUT must carry. Content-Length is signed too, and the browser sets it. */
  headers: Record<string, string>;
  key: string;
  /** Present for product images only. Customer files are private and have none. */
  publicUrl?: string;
  expiresInSeconds: number;
}

export interface SignInput {
  filename: string;
  contentType: string;
  sizeBytes: number;
  /** Admin only. "social" files an Instagram cover under its own prefix. */
  purpose?: 'social';
}

export type PutResult = { ok: true } | { ok: false; message: string };

/**
 * PUT a blob to a signed URL, with progress. XMLHttpRequest rather than fetch
 * because fetch cannot report upload progress, and a 40 MB STL over mobile data
 * is exactly when a person wants to see that something is happening.
 */
export function putToSignedUrl(
  signed: SignedUpload,
  body: Blob,
  onProgress?: (fraction: number) => void,
): Promise<PutResult> {
  return new Promise((resolve) => {
    const xhr = new XMLHttpRequest();
    xhr.open('PUT', signed.uploadUrl);
    for (const [name, value] of Object.entries(signed.headers)) {
      xhr.setRequestHeader(name, value);
    }
    xhr.timeout = 5 * 60 * 1000;
    if (onProgress) {
      xhr.upload.onprogress = (e) => {
        if (e.lengthComputable && e.total > 0) onProgress(e.loaded / e.total);
      };
    }
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) resolve({ ok: true });
      else if (xhr.status === 403) {
        resolve({
          ok: false,
          message: 'The file store refused the upload (403). The signed link may have expired — try again.',
        });
      } else resolve({ ok: false, message: `The file store answered ${xhr.status}.` });
    };
    // status 0 is what a CORS refusal looks like from script: the browser
    // hides the reason. It is by far the commonest first-time setup problem.
    xhr.onerror = () =>
      resolve({
        ok: false,
        message:
          'The upload could not reach the file store. Check your connection. If you are setting up the site, the bucket needs a CORS policy that allows PUT from this address.',
      });
    xhr.ontimeout = () => resolve({ ok: false, message: 'The upload took too long. Try again on a faster connection.' });
    xhr.send(body);
  });
}

const MAX_LONG_EDGE = 1600;

export interface PreparedImage {
  blob: Blob;
  filename: string;
  width: number | null;
  height: number | null;
}

/**
 * Shrink a product photo before it leaves the browser: long edge 1600px, WebP
 * at quality 0.82. A phone photo of 4–8 MB becomes roughly 100–200 KB, which is
 * what keeps the site inside R2's free tier and fast on a phone.
 *
 * If the browser cannot decode or encode it, the original is sent as is and the
 * server's 8 MB cap decides.
 */
export async function prepareProductImage(file: File): Promise<PreparedImage> {
  const original: PreparedImage = { blob: file, filename: file.name, width: null, height: null };
  try {
    const bitmap = await createImageBitmap(file);
    const scale = Math.min(1, MAX_LONG_EDGE / Math.max(bitmap.width, bitmap.height));
    const width = Math.max(1, Math.round(bitmap.width * scale));
    const height = Math.max(1, Math.round(bitmap.height * scale));

    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext('2d');
    if (!ctx) return { ...original, width: bitmap.width, height: bitmap.height };
    ctx.drawImage(bitmap, 0, 0, width, height);
    bitmap.close();

    const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/webp', 0.82));
    // Some browsers silently fall back to PNG when WebP encoding is missing.
    if (!blob || blob.type !== 'image/webp') {
      return { ...original, width, height };
    }
    const base = file.name.replace(/\.[^.]+$/, '') || 'image';
    return { blob, filename: `${base}.webp`, width, height };
  } catch {
    return original;
  }
}
