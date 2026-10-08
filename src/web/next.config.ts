import type { NextConfig } from 'next';

// The app is a static export: `pnpm build` writes plain files to out/, one
// HTML file per route (sign-in.html for /sign-in), and vein-api serves them
// on the API's origin (decision A0). No Next server runs in production, so
// nothing here may need one: no rewrites, headers, middleware, image
// optimisation or Server Actions.
const nextConfig: NextConfig = {
  output: 'export',
  trailingSlash: false,
  images: { unoptimized: true },
  // next dev would otherwise write src/web/AGENTS.md; this repository's
  // agent instructions live in the root AGENTS.md.
  agentRules: false,
};

export default nextConfig;
