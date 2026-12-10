import localFont from 'next/font/local';

/**
 * Inter for prose, JetBrains Mono for every number, label, nav item, button
 * and price. That split is the whole visual direction.
 *
 * The spec calls for `next/font/google`. This build runs in a sandbox with no
 * route to fonts.googleapis.com / fonts.gstatic.com, so the identical families
 * are self-hosted from their npm packages (@fontsource-variable/*) through
 * `next/font/local` instead. Both are variable fonts covering 400–700, so the
 * weights in the spec are all available. To go back to Google-hosted fonts,
 * replace this file's two declarations with:
 *
 *   import { Inter, JetBrains_Mono } from 'next/font/google';
 *   export const inter = Inter({ subsets: ['latin'], weight: ['400','500','600','700'], variable: '--font-inter', display: 'swap' });
 *   export const mono  = JetBrains_Mono({ subsets: ['latin'], weight: ['400','500','700'], variable: '--font-mono', display: 'swap' });
 *
 * Nothing else in the app references a font family directly.
 */

export const inter = localFont({
  src: [
    {
      path: '../assets/fonts/inter-latin-variable.woff2',
      weight: '100 900',
      style: 'normal',
    },
  ],
  variable: '--font-inter',
  display: 'swap',
  fallback: ['ui-sans-serif', 'system-ui', 'sans-serif'],
});

export const mono = localFont({
  src: [
    {
      path: '../assets/fonts/jetbrains-mono-latin-variable.woff2',
      weight: '100 800',
      style: 'normal',
    },
  ],
  variable: '--font-mono',
  display: 'swap',
  fallback: ['ui-monospace', 'monospace'],
});
