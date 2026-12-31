// GET /c returns the all-time totals per kind, for a public number on the homepage later.
export async function onRequestGet({ env }) {
  const { results } = await env.DB.prepare(
    "SELECT kind, SUM(n) AS n FROM counts WHERE kind NOT LIKE 'preview:%' GROUP BY kind",
  ).all();
  const totals = Object.fromEntries(results.map((r) => [r.kind, r.n]));
  return Response.json(totals, { headers: { "cache-control": "public, max-age=300" } });
}
