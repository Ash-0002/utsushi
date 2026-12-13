/**
 * The Instagram strip on the home page ("From the print room").
 *
 * Instagram's own embed needs an API token and a business account review, and
 * the oEmbed endpoint rate-limits hard on a free tier, so this is a plain list
 * of links: no API, no token, nothing to break and nothing to pay for.
 *
 * To add a reel: open it on Instagram, copy the permalink, screenshot or save
 * its cover, put the image in /public/reels/ and add an entry below. The
 * section renders nothing while this list is empty, so an unfinished strip
 * never ships five empty boxes to a customer.
 */

export interface Reel {
  /** The reel's permalink, e.g. https://www.instagram.com/reel/XXXXXXXXX/ */
  readonly href: string;
  /** A 9:16 cover image under /public, e.g. /reels/yarn-spinner.jpg */
  readonly image: string;
  /** Read out to screen readers in place of the image. */
  readonly alt: string;
}

export const REELS: readonly Reel[] = [
  {
    href: 'https://www.instagram.com/utsushi.in/',
    image: '/reels/laptop-stand.webp',
    alt: 'The 23 mm laptop stand in pink, on a cutting mat',
  },
  {
    href: 'https://www.instagram.com/utsushi.in/',
    image: '/reels/laptop-colours.webp',
    alt: 'The laptop stand in each of its colours',
  },
  {
    href: 'https://www.instagram.com/utsushi.in/',
    image: '/reels/suzuka.webp',
    alt: 'The Suzuka circuit poster, red sun on cream',
  },
  {
    href: 'https://www.instagram.com/utsushi.in/',
    image: '/reels/barcelona.webp',
    alt: 'The Barcelona circuit poster in Catalan colours',
  },
  {
    href: 'https://www.instagram.com/utsushi.in/',
    image: '/reels/arigato.webp',
    alt: 'The arigato thank-you card in washi and vermilion',
  },
];

/** The profile the strip links out to. Empty hides the "see more" link. */
export const INSTAGRAM_URL =
  process.env.NEXT_PUBLIC_INSTAGRAM || 'https://www.instagram.com/utsushi.in/';
