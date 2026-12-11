/** Mengubah tanggal lokal (YYYY-MM-DD dari <input type=date>) menjadi rentang RFC3339 awal/akhir hari di zona waktu browser. */
export function dayBoundsToIso(from: string, to: string): { from?: string; to?: string } {
  const out: { from?: string; to?: string } = {};
  const ok = /^\d{4}-\d{2}-\d{2}$/;
  if (ok.test(from)) { const [y, m, d] = from.split("-").map(Number); out.from = new Date(y, m - 1, d, 0, 0, 0, 0).toISOString(); }
  if (ok.test(to)) { const [y, m, d] = to.split("-").map(Number); out.to = new Date(y, m - 1, d, 23, 59, 59, 999).toISOString(); }
  return out;
}
