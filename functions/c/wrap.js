import { countInBackground } from "../_count.js";

// POST /c/wrap: the browser page sends one empty request when a wrap is drawn.
export function onRequestPost(ctx) {
  countInBackground(ctx, "wrap");
  return new Response(null, { status: 204, headers: { "cache-control": "no-store" } });
}
