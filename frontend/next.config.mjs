/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  images: {
    // Product media is served from an S3-compatible bucket (see docs/STORAGE_AND_MEDIA.md).
    remotePatterns: [{ protocol: 'https', hostname: '**' }],
  },
  eslint: {
    dirs: ['src'],
  },
};

export default nextConfig;
