import { afterEach, describe, expect, it, vi } from "vitest";
import { api, classifyError } from "../src/lib/api";
import { isActive, navItems } from "../src/lib/nav";
import { previewCsv, rowsSettingRole } from "../src/lib/csv";

describe("navItems", () => {
  it("non-admin tidak mendapat menu admin", () => {
    for (const r of ["employee", "agent", "team_lead", undefined] as const) expect(navItems(r).filter((i) => i.href.startsWith("/admin"))).toEqual([]);
    expect(navItems("employee").map((i) => i.href)).toEqual(["/", "/tickets", "/tickets/new"]);
    expect(navItems("employee").some((i) => i.href === "/settings/canned")).toBe(false);
    expect(navItems("agent").some((i) => i.href === "/settings/canned")).toBe(true);
  });
  it("admin mendapat menu admin", () => expect(navItems("admin").map((i) => i.href)).toContain("/admin/users"));
  it("isActive: beranda hanya cocok persis", () => {
    expect(isActive("/admin/users", "/")).toBe(false);
    expect(isActive("/admin/users/import", "/admin/users")).toBe(true);
    expect(isActive("/admin/users-x", "/admin/users")).toBe(false);
    expect(isActive("/tickets/new", "/tickets")).toBe(false);
    expect(isActive("/tickets/abc", "/tickets")).toBe(true);
  });
});

describe("classifyError", () => {
  it("bentuk baru", () => expect(classifyError(401, { error: { code: "auth.unauthenticated" } }).code).toBe("auth.unauthenticated"));
  it("bentuk lama 401 {message}", () => expect(classifyError(401, { message: "Unauthenticated." }).code).toBe("auth.unauthenticated"));
  it("CSRF mismatch 403 dan 419", () => {
    expect(classifyError(403, { message: "CSRF token mismatch." }).code).toBe("auth.csrf_mismatch");
    expect(classifyError(419, undefined).code).toBe("auth.csrf_mismatch");
  });
  it("403 biasa tidak dianggap CSRF", () => expect(classifyError(403, { error: { code: "auth.forbidden" } }).code).toBe("auth.forbidden"));
});

describe("api() CSRF", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("mengambil ulang token lalu mengulang sekali", async () => {
    vi.stubGlobal("document", { cookie: "XSRF-TOKEN=t" });
    const f = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ message: "CSRF token mismatch." }), { status: 403 }))
      .mockResolvedValueOnce(new Response("{}", { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ ok: 1 }), { status: 200 }));
    vi.stubGlobal("fetch", f);
    await expect(api("/api/x", { method: "POST", body: {} })).resolves.toEqual({ ok: 1 });
    expect(f.mock.calls.map((c) => c[0])).toEqual(["/api/x", "/api/me", "/api/x"]);
  });
  it("tetap gagal bila CSRF masih ditolak", async () => {
    vi.stubGlobal("document", { cookie: "" });
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ message: "CSRF token mismatch." }), { status: 403 })));
    await expect(api("/api/x", { method: "POST", body: {} })).rejects.toMatchObject({ code: "auth.csrf_mismatch" });
  });
});

describe("rowsSettingRole", () => {
  it("menghitung baris yang mengisi role", () => {
    expect(rowsSettingRole(previewCsv("email,name,role\na@x.id,A,agent\nb@x.id,B,\nc@x.id,C, admin \n"))).toBe(2);
    expect(rowsSettingRole(previewCsv("email,name\na@x.id,A\n"))).toBe(0);
  });
});
