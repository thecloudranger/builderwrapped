import { countInBackground } from "./_count.js";

// GET /install.sh serves the same file as before and counts one download.
export function onRequestGet(ctx) {
  countInBackground(ctx, "install-sh");
  return ctx.env.ASSETS.fetch(ctx.request);
}
