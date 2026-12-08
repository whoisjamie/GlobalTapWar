/** @type {import('next').NextConfig} */
const apiProxyTarget = process.env.API_PROXY_TARGET || 'http://localhost:8080';

const nextConfig = {
    output: 'standalone',
    async rewrites() {
        return [
            {
                source: '/api/:path*',
                destination: `${apiProxyTarget}/api/:path*`,
            },
        ];
    },
};

module.exports = nextConfig;
