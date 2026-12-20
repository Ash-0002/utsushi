import { timingSafeEqual } from 'node:crypto';
import { revalidatePath } from 'next/cache';

/**
 * Clears every cached storefront page so the next visit renders fresh data.
 *
 * Why it exists: the container image is built with no API to talk to, so
 * pages that read live data (home, policies, checkout) are baked with their
 * empty fallback. The container calls this once as it starts, before any
 * visitor can, and the shop never serves that placeholder. It is also the hook
 * for "an admin changed something, show it now".
 *
 * Guarded by a shared secret. Any failure answers 404 with an empty body, so a
 * probe learns neither that the route exists nor what was wrong.
 */
export const dynamic = 'force-dynamic';

function sameSecret(given: string, expected: string): boolean {
  const a = Buffer.from(given);
  const b = Buffer.from(expected);
  return a.length === b.length && timingSafeEqual(a, b);
}

export async function POST(request: Request): Promise<Response> {
  const expected = process.env.FRONTEND_REVALIDATE_SECRET ?? '';
  const given = request.headers.get('x-revalidate-secret') ?? '';

  // A short or missing secret switches the route off rather than guarding it
  // with something guessable.
  if (expected.length < 16 || !sameSecret(given, expected)) {
    return new Response(null, { status: 404 });
  }

  revalidatePath('/', 'layout');
  return Response.json({ revalidated: true });
}
