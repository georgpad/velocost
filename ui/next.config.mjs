/** @type {import('next').NextConfig} */
const nextConfig = {
  output: 'standalone',
  async rewrites() {
    const engineUrl = process.env.ENGINE_INTERNAL_URL || 'http://engine:8080';
    return [
      {
        source: '/api/v1/:path*',
        destination: `${engineUrl}/api/v1/:path*`,
      },
      {
        source: '/healthz',
        destination: `${engineUrl}/healthz`,
      },
    ];
  },
};

export default nextConfig;
