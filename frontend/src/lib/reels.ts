/**
 * The profile the home page's Instagram strip links out to.
 *
 * The posts themselves are no longer listed here. The owner adds, orders and
 * hides them in the admin panel (Instagram), and the home page reads them from
 * GET /api/v1/instagram. This file keeps only the profile address.
 */

/** The profile the strip links out to. Empty hides the "see more" link. */
export const INSTAGRAM_URL =
  process.env.NEXT_PUBLIC_INSTAGRAM || 'https://www.instagram.com/ut5ushi/';
