// usage: node e2e/support/page_route.mjs <route>   from frontend/: exits 2, naming the pages, when <route> is not one
import { existsSync, readdirSync } from 'node:fs';

const route = process.argv[2] ?? '';
if (!route || !existsSync(`src/routes/${route}`)) {
  const pages = readdirSync('src/routes', { withFileTypes: true })
    .filter((d) => d.isDirectory())
    .map((d) => d.name)
    .sort()
    .join(' ');
  console.error(`REFUSING: --route ${route} is not a page; the pages are: ${pages}`);
  process.exit(2);
}
