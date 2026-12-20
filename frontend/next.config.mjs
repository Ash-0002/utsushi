/** @type {import('next').NextConfig} */

// Product images come from the R2 bucket's public address. Naming that host
// (instead of "**") stops the image optimiser being usable as an open proxy
// for any site on the internet, which on a metered host is a bill.
// NEXT_PUBLIC_MEDIA_BASE_URL is the same value as the backend's
// R2_PUBLIC_BASE_URL. When it is unset (local development) any https host is
// allowed so nothing breaks before R2 is set up.
function mediaPatterns() {
  const raw = process.env.NEXT_PUBLIC_MEDIA_BASE_URL;
  if (!raw) return [{ protocol: 'https', hostname: '**' }];
  try {
    const u = new URL(raw);
    return [{ protocol: u.protocol.replace(':', ''), hostname: u.hostname }];
  } catch {
    return [{ protocol: 'https', hostname: '**' }];
  }
}

const nextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  // A self-contained server (server.js plus only the files it needs) is what
  // the container image runs; it keeps the image and its memory use small.
  output: 'standalone',
  images: {
    remotePatterns: mediaPatterns(),
  },
  eslint: {
    dirs: ['src'],
  },
  async headers() {
    // Pages reach the browser through the Go server, which adds nothing, so
    // the basics are set here. No Content-Security-Policy yet: Next.js needs
    // nonces for its inline scripts and that is its own piece of work.
    return [
      {
        source: '/:path*',
        headers: [
          { key: 'X-Content-Type-Options', value: 'nosniff' },
          { key: 'X-Frame-Options', value: 'DENY' },
          { key: 'Referrer-Policy', value: 'strict-origin-when-cross-origin' },
          { key: 'Strict-Transport-Security', value: 'max-age=31536000' },
        ],
      },
    ];
  },
};

export default nextConfig;
