import type { Metadata, Viewport } from 'next';
import { inter, mono } from './fonts';
import { SITE_NAME, SITE_TAGLINE, SITE_URL } from '@/lib/site';
import '@/styles/globals.css';

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: {
    default: `${SITE_NAME} — made-to-order 3D printing, Noida`,
    template: `%s · ${SITE_NAME}`,
  },
  description: SITE_TAGLINE,
  openGraph: {
    type: 'website',
    siteName: SITE_NAME,
    title: `${SITE_NAME} — made-to-order 3D printing, Noida`,
    description: SITE_TAGLINE,
  },
};

export const viewport: Viewport = {
  // The one literal colour in the app: a meta tag cannot read a CSS variable.
  // Keep it in step with --void in src/styles/tokens.css.
  themeColor: '#FAF7F0',
  colorScheme: 'light',
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en-IN" className={`${inter.variable} ${mono.variable}`}>
      <body className="min-h-dvh bg-void text-bone antialiased">{children}</body>
    </html>
  );
}
