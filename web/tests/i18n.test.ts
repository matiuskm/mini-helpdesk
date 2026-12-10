// TC-F16-03: kunci terjemahan ID dan EN harus identik
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const load = (l: string) => JSON.parse(readFileSync(`messages/${l}.json`, "utf8"));
function keys(o: unknown, p = ""): string[] {
  return typeof o === "object" && o !== null
    ? Object.entries(o).flatMap(([k, v]) => keys(v, p ? `${p}.${k}` : k))
    : [p];
}
describe("i18n", () => {
  const id = keys(load("id")).sort(), en = keys(load("en")).sort();
  it("kunci ID == EN", () => expect(id).toEqual(en));
  it("tidak ada nilai kosong", () => {
    for (const l of ["id", "en"]) for (const k of keys(load(l))) {
      const v = k.split(".").reduce((a: any, c) => a?.[c], load(l));
      expect(String(v).trim().length, `${l}:${k}`).toBeGreaterThan(0);
    }
  });
});
