// The counter adds 1 to today's total for one kind and the visitor's country.
// It stores nothing else: no IP address, no user agent, no cookie, no ID.
// The command line tool never calls it; only the installers and the browser page do.

const KINDS = new Set(["wrap", "install-sh", "install-ps1"]);
const PRODUCTION = new Set(["builderwrapped.com", "www.builderwrapped.com"]);
const BOTS = /bot|crawl|spider|preview|monitor/i;

export async function count(env, request, kind) {
  if (!env.DB || !KINDS.has(kind)) return;
  if (BOTS.test(request.headers.get("user-agent") || "")) return;
  const host = new URL(request.url).hostname;
  const key = PRODUCTION.has(host) ? kind : `preview:${kind}`;
  const day = new Date().toISOString().slice(0, 10);
  const country = request.cf?.country || "XX";
  await env.DB.prepare(
    "INSERT INTO counts (day, kind, country, n) VALUES (?1, ?2, ?3, 1) " +
      "ON CONFLICT (day, kind, country) DO UPDATE SET n = n + 1",
  )
    .bind(day, key, country)
    .run();
}

// countInBackground keeps a slow or failing count from delaying the response.
export function countInBackground(ctx, kind) {
  ctx.waitUntil(count(ctx.env, ctx.request, kind).catch(() => {}));
}
