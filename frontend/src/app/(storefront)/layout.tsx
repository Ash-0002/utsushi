import { AnnouncementBar } from '@/components/storefront/AnnouncementBar';
import { Footer, Header } from '@/components/storefront';

/** The public shell: a header, the page, a footer. No login anywhere in it. */
export default function StorefrontLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col">
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50 focus:rounded focus:bg-accent focus:px-4 focus:py-2 focus:font-mono focus:text-xs focus:uppercase focus:text-accent-ink"
      >
        Skip to content
      </a>
      {/* Above the sticky header, so it scrolls away instead of covering it. */}
      <AnnouncementBar />
      <Header />
      <main id="main" className="flex-1">
        {children}
      </main>
      <Footer />
    </div>
  );
}
