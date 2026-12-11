import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { DEFAULT_LIMITS, validateBatch, validateFile } from "../src/lib/attachments";
import { applyFormat, parseBlocks, parseInline, safeHref } from "../src/lib/md";
import { DEFAULT_FILTERS, activeChips, filtersToView, parseFilters, removeChip, toApiQuery, toPageQuery, viewToFilters } from "../src/lib/ticketFilters";
import { allowedStatusTargets, computePriority, editSecondsLeft, flattenCategories, formatCountdown, mergeTimeline, reopenDaysLeft } from "../src/lib/tickets";

const M = [[1, 2, 3], [2, 3, 4], [3, 4, 4]];

describe("computePriority", () => {
  it("membaca matriks baris=impact kolom=urgency", () => {
    expect(computePriority(M, 1, 1)).toBe(1); expect(computePriority(M, 1, 3)).toBe(3); expect(computePriority(M, 3, 2)).toBe(4);
  });
  it("di luar jangkauan / matriks kosong -> null", () => { expect(computePriority(M, 4, 1)).toBeNull(); expect(computePriority(undefined, 1, 1)).toBeNull(); });
});

describe("transisi status", () => {
  it("staf", () => {
    expect(allowedStatusTargets("new", true)).toEqual(["open"]);
    expect(allowedStatusTargets("open", true)).toEqual(["pending", "resolved"]);
    expect(allowedStatusTargets("closed", true)).toEqual([]);
  });
  it("pemohon hanya resolved -> closed", () => {
    expect(allowedStatusTargets("resolved", false)).toEqual(["closed"]);
    expect(allowedStatusTargets("open", false)).toEqual([]);
  });
});

describe("waktu sunting 5 menit & buka kembali", () => {
  const t0 = Date.parse("2026-01-01T10:00:00Z");
  it("sisa detik", () => {
    expect(editSecondsLeft("2026-01-01T10:00:00Z", 5, t0 + 60_000)).toBe(240);
    expect(editSecondsLeft("2026-01-01T10:00:00Z", 5, t0 + 6 * 60_000)).toBe(0);
  });
  it("format hitung mundur", () => { expect(formatCountdown(240)).toBe("4:00"); expect(formatCountdown(65)).toBe("1:05"); });
  it("hari buka kembali", () => {
    expect(reopenDaysLeft("2026-01-08T10:00:00Z", t0)).toBe(7);
    expect(reopenDaysLeft("2025-12-31T10:00:00Z", t0)).toBe(0);
    expect(reopenDaysLeft(null, t0)).toBeNull();
  });
});

describe("filter <-> URL", () => {
  it("parse nilai tak valid jatuh ke default", () => {
    const f = parseFilters(new URLSearchParams("sort=hack&dir=x&page=-3&priority=1,9,2&created_from=bukan"));
    expect(f.sort).toBe("updated_at"); expect(f.dir).toBe("desc"); expect(f.page).toBe(1); expect(f.priority).toEqual(["1", "2"]); expect(f.created_from).toBe("");
  });
  it("round trip & URL pendek untuk default", () => {
    expect(toPageQuery(DEFAULT_FILTERS).toString()).toBe("");
    const f = parseFilters(new URLSearchParams("q=vpn&status=new,open&mine=1&page=3&sort=priority&dir=asc"));
    expect(parseFilters(toPageQuery(f))).toEqual(f);
  });
  it("chip dan penghapusannya", () => {
    const f = parseFilters(new URLSearchParams("status=new,open&category_id=abc&mine=1"));
    expect(activeChips(f).map((c) => c.key)).toEqual(["status:new", "status:open", "category_id", "mine"]);
    const r = removeChip(removeChip(f, "status:new"), "mine");
    expect(r.status).toEqual(["open"]); expect(r.mine).toBe(false); expect(r.page).toBe(1);
  });
  it("query API membawa per_page, sort, dan tanggal RFC 3339", () => {
    const q = new URLSearchParams(toApiQuery(parseFilters(new URLSearchParams("created_from=2026-01-05")), 25));
    expect(q.get("per_page")).toBe("25"); expect(q.get("sort")).toBe("updated_at"); expect(q.get("created_from")).toMatch(/^\d{4}-\d{2}-\d{2}T/);
  });
  it("saved view round trip", () => {
    const f = parseFilters(new URLSearchParams("q=a&status=open&sort=created_at&page=4"));
    const v = filtersToView(f);
    expect(v.filters.page).toBeUndefined();
    expect(viewToFilters(v)).toEqual({ ...f, page: 1 });
  });
});

describe("validasi lampiran klien", () => {
  it("menerima tipe diizinkan", () => expect(validateFile({ name: "laporan.pdf", size: 3 * 1024 * 1024 })).toBeNull());
  it("menolak berkas berbahaya, ganda, tanpa ekstensi, terlalu besar", () => {
    expect(validateFile({ name: "a.exe", size: 10 })).toBe("type");
    expect(validateFile({ name: "laporan.pdf.exe", size: 10 })).toBe("type");
    expect(validateFile({ name: "a.exe.pdf", size: 10 })).toBe("double_ext");
    expect(validateFile({ name: "README", size: 10 })).toBe("no_ext");
    expect(validateFile({ name: "x.svg", size: 10 })).toBe("type");
    expect(validateFile({ name: "x.pdf", size: DEFAULT_LIMITS.max_file_bytes + 1 })).toBe("too_big");
    expect(validateFile({ name: "x.pdf", size: 0 })).toBe("empty");
  });
  it("batas jumlah dan total", () => {
    const ok = Array.from({ length: 6 }, (_, i) => ({ name: `f${i}.pdf`, size: 1 }));
    expect(validateBatch(ok).global).toBe("too_many");
    expect(validateBatch(ok.slice(0, 2), 4).global).toBe("too_many");
    expect(validateBatch([{ name: "a.pdf", size: 9_000_000 }, { name: "b.pdf", size: 9_000_000 }, { name: "c.pdf", size: 9_000_000 }]).global).toBe("total_big");
  });
});

describe("markdown subset", () => {
  it("tautan berbahaya tidak dibuat tautan", () => {
    expect(safeHref("javascript:alert(1)")).toBeNull(); expect(safeHref("https://a.id/x")).toBe("https://a.id/x");
    expect(parseInline("[x](javascript:alert(1))").some((i) => i.t === "a")).toBe(false);
  });
  it("blok: paragraf, daftar, kutipan, kode", () => {
    const b = parseBlocks("halo **tebal**\n\n- a\n- b\n\n> q\n\n```\ncode\n```");
    expect(b.map((x) => x.t)).toEqual(["p", "ul", "quote", "pre"]);
  });
  it("HTML mentah tetap teks (tidak ada elemen)", () => {
    const b = parseBlocks("<script>alert(1)</script>");
    expect(b).toEqual([{ t: "p", inl: [{ t: "text", v: "<script>alert(1)</script>" }] }]);
  });
  it("toolbar membungkus seleksi", () => {
    expect(applyFormat("halo dunia", 5, 10, "bold").text).toBe("halo **dunia**");
    expect(applyFormat("a\nb", 0, 3, "ul").text).toBe("- a\n- b");
  });
});

describe("timeline & kategori", () => {
  it("gabungan urut waktu dan membuang event komentar", () => {
    const c = { id: "c1", created_at: "2026-01-01T10:05:00Z" } as never;
    const ev = [{ id: 1, type: "status_changed", created_at: "2026-01-01T10:00:00Z" }, { id: 2, type: "comment_added", created_at: "2026-01-01T10:05:00Z" }, { id: 3, type: "assigned", created_at: "2026-01-01T10:10:00Z" }] as never;
    expect(mergeTimeline([c], ev).map((i) => i.kind + ":" + (i.kind === "comment" ? "c1" : i.e.id))).toEqual(["event:1", "comment:c1", "event:3"]);
  });
  it("flattenCategories dua tingkat", () => {
    const r = flattenCategories([{ id: "a", parent_id: null, name_id: "Jaringan", name_en: "Network", default_team_id: null, is_active: true, children: [{ id: "b", parent_id: "a", name_id: "VPN", name_en: "VPN", default_team_id: null, is_active: true }] }], "en");
    expect(r).toEqual([{ id: "a", label: "Network", parent: true }, { id: "b", label: "Network / VPN", parent: false }]);
  });
});

describe("kunci i18n dinamis", () => {
  const m = JSON.parse(readFileSync("messages/id.json", "utf8"));
  it("keluarga kunci yang dibangun saat runtime ada", () => {
    for (const k of ["type_incident", "type_request", "type_question", "sort_updated_at", "sort_created_at", "sort_priority", "sort_number", "sort_status", "pr_requester", "pr_third_party"]) expect(m.tickets[k], k).toBeTruthy();
    for (const n of [1, 2, 3]) { expect(m.ticketForm[`impact_${n}`]).toBeTruthy(); expect(m.ticketForm[`urgency_${n}`]).toBeTruthy(); }
    for (const k of ["related", "parent", "child", "duplicate_of", "duplicated_by"]) expect(m.ticketDetail[`link_${k}`], k).toBeTruthy();
    for (const k of ["uploading", "scanning", "clean", "infected", "failed"]) expect(m.attach[`s_${k}`], k).toBeTruthy();
    for (const k of ["empty", "too_big", "type", "no_ext", "double_ext", "name_long", "too_many", "total_big"]) expect(m.attach[`p_${k}`], k).toBeTruthy();
  });
});

import { EVENT_TYPES, eventKey } from "../src/lib/tickets";
import { fromLimitsForm, toLimitsForm, validateBatch as vb } from "../src/lib/attachments";
import { classifyError } from "../src/lib/api";
import { ApiError } from "../src/lib/api";
import { errorParams } from "../src/lib/format";

describe("P-02 lanjutan", () => {
  const m = JSON.parse(readFileSync("messages/id.json", "utf8"));
  const en = JSON.parse(readFileSync("messages/en.json", "utf8"));
  it("20 tipe event punya label ID dan EN", () => {
    expect(EVENT_TYPES.length).toBe(20);
    for (const e of EVENT_TYPES) { expect(m.timeline[eventKey(e)], e).toBeTruthy(); expect(en.timeline[eventKey(e)], e).toBeTruthy(); }
  });
  it("semua kode galat lampiran punya pesan ID dan EN", () => {
    for (const c of ["file_too_large", "reply_too_large", "ticket_too_large", "request_too_large", "type_not_allowed", "type_mismatch", "no_extension", "double_extension", "name_invalid", "empty", "no_file", "too_many_files", "image_dimensions", "macro_not_allowed", "zip_suspicious", "invalid_file", "quota_exceeded", "rate_limited", "multipart_required", "not_available"]) {
      expect(m.errors.attachment[c], c).toBeTruthy(); expect(en.errors.attachment[c], c).toBeTruthy();
    }
  });
  it("413 dari proxy (HTML, tanpa JSON) -> request_too_large", () => expect(classifyError(413, undefined).code).toBe("attachment.request_too_large"));
  it("parameter pesan: *_bytes diformat ukuran, lainnya apa adanya", () => {
    const p = errorParams(new ApiError(413, "attachment.file_too_large", { max_bytes: String(10 * 1024 * 1024), max_files: "5" }));
    expect(p.max_bytes).toBe("10.0 MB"); expect(p.max_files).toBe("5");
    expect(errorParams(new ApiError(429, "attachment.rate_limited", {}, 900)).minutes).toBe(15);
  });
  it("kuota harian ikut divalidasi", () => {
    const f = [{ name: "a.pdf", size: 5_000_000 }];
    expect(vb(f, 0, DEFAULT_LIMITS, { limit_bytes: 10, used_bytes: 8, remaining_bytes: 2_000_000 }).global).toBe("quota");
    expect(vb(f, 0, DEFAULT_LIMITS, null).global).toBeNull();
    expect(vb(f, 0, { ...DEFAULT_LIMITS, max_files_per_reply: 0 }).global).toBe("too_many");
  });
  it("form batas lampiran bolak-balik (MiB <-> byte)", () => {
    expect(fromLimitsForm(toLimitsForm(DEFAULT_LIMITS))).toEqual(DEFAULT_LIMITS);
    expect(toLimitsForm(DEFAULT_LIMITS).max_file_bytes).toBe("10");
  });
});
