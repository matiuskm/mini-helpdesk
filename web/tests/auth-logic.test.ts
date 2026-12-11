import { describe, expect, it, vi, afterEach } from "vitest";
import { ApiError, api, errorKey, setApiHooks } from "../src/lib/api";
import { guardDecision } from "../src/lib/guard";
import { messageFor, fieldMessages } from "../src/lib/format";
import { checkNewPassword } from "../src/lib/password";
import { qs } from "../src/lib/query";
import { dayBoundsToIso } from "../src/lib/dates";
import { groupSecret, normalizeRecoveryCode, normalizeTotp } from "../src/lib/twofa";

const u = (role: string, must = false) => ({ role: role as never, must_change_password: must });

describe("guardDecision", () => {
  it("memuat selama loading", () => expect(guardDecision(null, true)).toEqual({ kind: "loading" }));
  it("belum login -> /login", () => expect(guardDecision(null, false)).toEqual({ kind: "redirect", to: "/login" }));
  it("wajib ganti password -> /change-password", () => expect(guardDecision(u("agent", true), false)).toEqual({ kind: "redirect", to: "/change-password" }));
  it("halaman ganti password boleh saat wajib ganti", () => expect(guardDecision(u("agent", true), false, { allowMustChange: true }).kind).toBe("ok"));
  it("peran tidak sesuai -> beranda", () => expect(guardDecision(u("agent"), false, { roles: ["admin"] })).toEqual({ kind: "redirect", to: "/" }));
  it("peran sesuai -> ok", () => expect(guardDecision(u("admin"), false, { roles: ["admin"] }).kind).toBe("ok"));
});

describe("api()", () => {
  afterEach(() => { vi.unstubAllGlobals(); setApiHooks({}); });
  const respond = (status: number, body: unknown) => vi.fn(async () => new Response(JSON.stringify(body), { status }));

  it("menyertakan X-XSRF-TOKEN pada mutasi, bukan pada GET", async () => {
    vi.stubGlobal("document", { cookie: "a=1; XSRF-TOKEN=abc%3D%3D" });
    const f = respond(200, { ok: 1 });
    vi.stubGlobal("fetch", f);
    await api("/api/x", { method: "POST", body: {} });
    await api("/api/x");
    expect((f.mock.calls[0] as unknown as [string, RequestInit])[1].headers).toMatchObject({ "X-XSRF-TOKEN": "abc==" });
    expect(((f.mock.calls[1] as unknown as [string, RequestInit])[1].headers as Record<string, string>)["X-XSRF-TOKEN"]).toBeUndefined();
  });
  it("mengurai galat API termasuk retry_after dan fields", async () => {
    vi.stubGlobal("document", { cookie: "" });
    vi.stubGlobal("fetch", respond(429, { error: { code: "auth.too_many_attempts", retry_after: 600 } }));
    await expect(api("/api/auth/login", { method: "POST", body: {} })).rejects.toMatchObject({ status: 429, code: "auth.too_many_attempts", retryAfter: 600 });
    vi.stubGlobal("fetch", respond(422, { error: { code: "validation", fields: { password: "password.common" } } }));
    await expect(api("/api/x", { method: "POST", body: {} })).rejects.toMatchObject({ fields: { password: "password.common" } });
  });
  it("memanggil hook saat sesi berakhir", async () => {
    vi.stubGlobal("document", { cookie: "" });
    vi.stubGlobal("fetch", respond(401, { error: { code: "auth.session_expired" } }));
    const h = vi.fn(); setApiHooks({ onUnauthenticated: h });
    await expect(api("/api/me")).rejects.toBeInstanceOf(ApiError);
    expect(h).toHaveBeenCalledOnce();
  });
  it("galat jaringan -> kode network", async () => {
    vi.stubGlobal("document", { cookie: "" });
    vi.stubGlobal("fetch", vi.fn(async () => { throw new Error("x"); }));
    await expect(api("/api/me")).rejects.toMatchObject({ code: "network" });
  });
  it("errorKey menolak kode tak aman", () => { expect(errorKey("auth.x")).toBe("auth.x"); expect(errorKey("<b>")).toBe("unknown"); });
});

describe("pesan galat", () => {
  const t = (k: string, v?: Record<string, string | number>) => (k === "auth.too_many_attempts" ? `tunggu ${v?.minutes}` : k === "unknown" ? "unknown" : k);
  it("menghitung menit lockout (dibulatkan ke atas)", () => expect(messageFor(new ApiError(429, "auth.too_many_attempts", {}, 601), t)).toBe("tunggu 11"));
  it("non-ApiError -> unknown", () => expect(messageFor(new Error("x"), t)).toBe("unknown"));
  it("fieldMessages mengganti titik dengan underscore", () => expect(fieldMessages(new ApiError(422, "validation", { password: "password.too_short" }), t)).toEqual({ password: "password_too_short" }));
});

describe("helper", () => {
  it("checkNewPassword", () => {
    expect(checkNewPassword("short", "short")).toBe("password_too_short");
    expect(checkNewPassword("a".repeat(65), "a".repeat(65))).toBe("password_too_long");
    expect(checkNewPassword("a".repeat(12), "b".repeat(12))).toBe("mismatch");
    expect(checkNewPassword("a".repeat(12), "a".repeat(12))).toBeNull();
  });
  it("qs membuang nilai kosong", () => { expect(qs({ a: "x", b: "", c: undefined, d: 2 })).toBe("?a=x&d=2"); expect(qs({})).toBe(""); });
  it("dayBoundsToIso", () => {
    const r = dayBoundsToIso("2026-01-05", "2026-01-05");
    expect(new Date(r.from!).getTime()).toBeLessThan(new Date(r.to!).getTime());
    expect(dayBoundsToIso("", "bad")).toEqual({});
  });
  it("normalisasi kode 2FA", () => {
    expect(normalizeTotp("123 456")).toBe("123456");
    expect(normalizeRecoveryCode(" ABCDE-12345 ")).toBe("abcde-12345");
    expect(groupSecret("ABCDEFGHIJ")).toBe("ABCD EFGH IJ");
  });
});
