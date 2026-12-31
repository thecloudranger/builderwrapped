import { countInBackground } from "./_count.js";

// GET /install.ps1 serves the same file as before and counts one download.
export function onRequestGet(ctx) {
  countInBackground(ctx, "install-ps1");
  return ctx.env.ASSETS.fetch(ctx.request);
}
