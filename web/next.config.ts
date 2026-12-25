import type { NextConfig } from "next";

const config: NextConfig = {
  output: "standalone",
  devIndicators: false,
  poweredByHeader: false,
  async redirects() {
    return [
      { source: "/docs/:slug", destination: "/posts/:slug", permanent: true },
      { source: "/workspace", destination: "/admin", permanent: true },
      {
        source: "/workspace/documents/:path*",
        destination: "/admin/posts/:path*",
        permanent: true,
      },
      {
        source: "/workspace/files",
        destination: "/admin/media",
        permanent: true,
      },
      {
        source: "/workspace/settings/site",
        destination: "/admin/settings",
        permanent: true,
      },
    ];
  },
  async headers() {
    return [
      {
        source: "/hero-valley.webp",
        headers: [{ key: "Cache-Control", value: "public, max-age=86400" }],
      },
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "same-origin" },
          { key: "X-Frame-Options", value: "DENY" },
        ],
      },
      ...[
        "/workspace/:path*",
        "/admin/:path*",
        "/login",
        "/force-password-change",
      ].map((source) => ({
        source,
        headers: [
          { key: "X-Robots-Tag", value: "noindex, nofollow, noarchive" },
          { key: "Cache-Control", value: "private, no-store" },
        ],
      })),
      {
        source: "/api/:path*",
        headers: [
          { key: "X-Robots-Tag", value: "noindex, nofollow, noarchive" },
        ],
      },
      {
        source: "/:page(login|force-password-change)/:path*",
        headers: [{ key: "Referrer-Policy", value: "no-referrer" }],
      },
    ];
  },
};
export default config;
