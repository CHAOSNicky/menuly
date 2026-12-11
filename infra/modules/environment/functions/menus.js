// Viewer-request function of the public-menu distribution ({slug}.<env domain>).
// Design: prep/origin-resilience-design.md §5.4–5.5; doc 03 §4, §7.3.
//
// - Rejects hosts that are not a valid slug (D-02) with 404.
// - Retired slug: 301 to the current slug's host (KeyValueStore: old -> new).
// - /api/public/menus/{slug}: the slug in the path must equal the host's slug,
//   otherwise 404 at the edge, before the cache and before either origin, so
//   the S3 fallback can never serve another restaurant's menu.
// - Sets X-Menuly-Viewer-Host, overwriting any value the viewer sent; the
//   viewer Host is never forwarded to the API origin.
// - Other /api/ paths: 404 (only the public menu API is routed here).
// - Single-page app: paths without a file extension load /index.html.
import cf from "cloudfront";

const kvs = cf.kvs("${kvs_id}");
const SUFFIX = ".${env_domain}";
const SLUG = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const MENU_PREFIX = "/api/public/menus/";

function notFound() {
  return { statusCode: 404, statusDescription: "Not Found" };
}

function hasExtension(uri) {
  const last = uri.substring(uri.lastIndexOf("/") + 1);
  return last.indexOf(".") > 0;
}

async function handler(event) {
  const request = event.request;
  const host = (request.headers.host ? request.headers.host.value : "").toLowerCase();
  if (!host.endsWith(SUFFIX)) {
    return notFound();
  }
  const slug = host.substring(0, host.length - SUFFIX.length);
  if (slug.length < 3 || slug.length > 40 || !SLUG.test(slug)) {
    return notFound();
  }

  let current = null;
  try {
    current = await kvs.get(slug);
  } catch (err) {
    current = null; // key not present: not a retired slug
  }
  if (current && current !== slug) {
    return {
      statusCode: 301,
      statusDescription: "Moved Permanently",
      headers: {
        location: { value: "https://" + current + SUFFIX + request.uri },
        "cache-control": { value: "public, max-age=3600" },
      },
    };
  }

  delete request.headers["x-menuly-viewer-host"];
  if (request.uri.startsWith(MENU_PREFIX)) {
    if (request.uri.substring(MENU_PREFIX.length) !== slug) {
      return notFound();
    }
    request.querystring = {};
    request.headers["x-menuly-viewer-host"] = { value: host };
    return request;
  }
  if (request.uri.startsWith("/api/")) {
    return notFound();
  }
  if (request.uri.startsWith("/img/") || request.uri.startsWith("/errors/")) {
    return request;
  }
  if (!hasExtension(request.uri)) {
    request.uri = "/index.html";
  }
  return request;
}
