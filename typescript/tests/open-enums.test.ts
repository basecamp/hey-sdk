/**
 * Open enums and dates. Expectations come from openapi.json read through the
 * generator's collapse, never from the generated constants, so a generator that
 * dropped a value or spelled two values as one key fails here. Values stay the
 * strings HEY sent: an unknown one reads and re-encodes unchanged, and dates and
 * timestamps are never parsed.
 */
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { enumKey, render, type Behavior, type Spec } from "../scripts/generate.js";
import { collapseOpenEnum, collapseOpenEnums } from "../scripts/open-enum-collapse.js";
import * as enums from "../src/generated/enums.js";
import * as root from "../src/index.js";
import { HeyClient, type components, type OperationData } from "../src/index.js";

const read = (path: string) => JSON.parse(readFileSync(new URL(path, import.meta.url), "utf8"));
const contract = read("../../spec/open-enum-collapse.json");
const raw = read("../../openapi.json") as Spec;
const behavior = read("../../behavior-model.json") as Behavior;
const schemas = collapseOpenEnums(raw).components.schemas as Record<string, { enum?: string[] }>;
const specEnums = Object.entries(schemas).filter(([, s]) => Array.isArray(s.enum)) as [string, { enum: string[] }][];
const schemaTs = readFileSync(new URL("../src/generated/schema.ts", import.meta.url), "utf8");

describe("open-enum collapse (spec/open-enum-collapse.json)", () => {
  it("reads the anyOf wrapper back as one enum, key order included", () => {
    expect(JSON.stringify(collapseOpenEnums(contract.wrapped))).toBe(JSON.stringify(contract.collapsed));
  });

  it("leaves the collapsed form as it is", () => {
    expect(JSON.stringify(collapseOpenEnums(contract.collapsed))).toBe(JSON.stringify(contract.collapsed));
  });

  it("does not modify its input", () => {
    const before = JSON.stringify(contract.wrapped);
    collapseOpenEnums(contract.wrapped);
    expect(JSON.stringify(contract.wrapped)).toBe(before);
  });

  it("has refusals to check", () => expect(contract.refused.length).toBeGreaterThan(0));
  for (const { why, schema } of contract.refused as { why: string; schema: Record<string, unknown> }[])
    it(`refuses: ${why}`, () => {
      expect(() => collapseOpenEnum("Bad", schema)).toThrow(/Bad/);
      expect(() => collapseOpenEnums({ components: { schemas: { Bad: schema } } })).toThrow(/Bad/);
    });

  it("leaves no wrapper in openapi.json", () => {
    for (const s of Object.values(schemas)) expect((s as Record<string, unknown>).anyOf).toBeUndefined();
  });
});

describe("open enum constants", () => {
  it("covers the eighteen open enums the spec declares", () => {
    expect(specEnums.map(([name]) => name).sort()).toEqual([
      "AccountExportKind",
      "AccountExportStatus",
      "AccountFamilyRole",
      "AccountPurpose",
      "AccountStatus",
      "AppStore",
      "AttendanceStatus",
      "AutoResponderAudience",
      "BillingClose",
      "BillingDuration",
      "BillingFrequency",
      "BillingState",
      "CalendarKind",
      "ClearanceStatus",
      "FamilyRelationKind",
      "IcalEventState",
      "RecyclerPeriod",
      "TimeFormat",
    ]);
    expect(Object.keys(enums).sort()).toEqual(specEnums.map(([name]) => name).sort());
  });

  it.each(specEnums)("%s: one distinct key per spec value, exported from the package root", (name, schema) => {
    const constants = (enums as Record<string, Record<string, string>>)[name]!;
    expect(Object.values(constants)).toEqual(schema.enum);
    expect(new Set(Object.keys(constants)).size).toBe(schema.enum.length);
    for (const [key, value] of Object.entries(constants)) {
      expect(key).toMatch(/^[A-Z][A-Za-z0-9]*$/);
      expect(enumKey(value)).toBe(key);
    }
    expect((root as Record<string, unknown>)[name]).toBe(constants);
  });

  it.each(specEnums)("%s: schema.ts widens the union with (string & {})", (name, schema) => {
    const union = schema.enum.map((v) => JSON.stringify(v)).join(" | ");
    expect(schemaTs).toContain(`        ${name}: ${union} | (string & {});\n`);
    expect(schemaTs).not.toContain(`        ${name}: ${union};\n`);
  });

  it("spells values as readable keys", () => {
    expect(enums.TimeFormat.TwentyFourHour).toBe("twenty_four_hour");
    expect(enums.AttendanceStatus.NeedsAction).toBe("needs_action");
    expect(enumKey("Calendar::Event")).toBe("CalendarEvent");
    expect(enumKey("2fa")).toBe("V2fa");
  });

  it("types members as the open enum: known constants and unknown strings both assign", () => {
    const known: components["schemas"]["Account"]["status"] = enums.AccountStatus.Active;
    const unknown: root.AccountStatus = "suspended";
    const kind: NonNullable<components["schemas"]["Calendar"]["kind"]> = "birthdays";
    // @ts-expect-error An open enum is still a string, not any value.
    const number: root.TimeFormat = 24;
    expect([known, unknown, kind, number]).toEqual(["active", "suspended", "birthdays", 24]);
  });
});

describe("the generator", () => {
  const mini = (properties: Record<string, unknown>, extra: Record<string, unknown> = {}) =>
    ({ openapi: "3.1.0", info: { title: "mini", version: "1" }, paths: {}, components: { schemas: { Thing: { type: "object", properties }, ...extra } } }) as Spec;
  const empty = { operations: {} } as Behavior;

  it("types a date or a timestamp by its declared format alone, never by its name", async () => {
    const out = (await render(
      mini({
        starts_at: { type: "string" },
        trial_ends_on: { type: "string" },
        due_date: { type: "string" },
        day: { type: "string", format: "date" },
        moment: { type: "string", format: "date-time" },
      }),
      empty,
    ))["schema.ts"]!;
    // The line before each member is its JSDoc, if it has one.
    const lines = out.split("\n");
    const doc = (member: string) => lines[lines.findIndex((l) => l.trim() === `${member}?: string;`) - 1]!;
    expect(out.match(/Format: /g)).toHaveLength(2);
    expect(doc("day")).toContain("Format: date */");
    expect(doc("moment")).toContain("Format: date-time */");
    for (const member of ["starts_at", "trial_ends_on", "due_date"]) expect(doc(member)).not.toContain("Format");
  });

  it("reads the members openapi.json declares as dates", () => {
    for (const [schema, member] of [
      ["Account", "trial_ends_on"],
      ["CalendarTodoPayload", "starts_at"],
      ["CalendarTodoChanges", "starts_at"],
    ])
      expect(schemaTs).toMatch(
        new RegExp(`        ${schema}: \\{[^}]*?Format: date\\n[^}]*?\\n\\s+${member}\\?: string;`),
      );
  });

  it("refuses an enum not marked open, and a wrapper not marked open", async () => {
    await expect(render(mini({}, { Closed: { type: "string", enum: ["a"] } }), empty)).rejects.toThrow(/Closed/);
    await expect(
      render(mini({}, { Bad: { anyOf: [{ type: "string", enum: ["a"] }, { type: "string" }] } }), empty),
    ).rejects.toThrow(/Bad/);
  });

  it("emits an open enum's constants and widened type from the wrapped form", async () => {
    const out = await render(
      mini({ s: { $ref: "#/components/schemas/S" } }, { S: contract.wrapped.components.schemas.Status }),
      empty,
    );
    expect(out["schema.ts"]).toContain(`S: "active" | "twenty_four_hour" | (string & {});`);
    expect(out["enums.ts"]).toContain(`export const S = {\n  Active: "active",\n  TwentyFourHour: "twenty_four_hour",\n} as const;`);
  });

  it("generates what is checked in from the document as it is", async () => {
    const out = await render(raw, behavior);
    expect(out["enums.ts"]).toBe(readFileSync(new URL("../src/generated/enums.ts", import.meta.url), "utf8"));
  });
});

describe("typed values on the wire", () => {
  const identity = {
    id: 1,
    name: "Ann",
    time_format: "twenty_four_hour",
    accounts: [
      { id: 10, name: "Home", status: "suspended", purpose: "work", trial: true, trial_ends_on: "2024-02-29" },
      { id: 11, name: "Acme", status: "active", purpose: "domains", trial: false },
    ],
  };
  const client = (body: unknown) => new HeyClient({ token: "test", fetch: async () => Response.json(body) });

  it("reads an unknown value and a date as sent, and re-encodes them unchanged", async () => {
    const got = (await client(identity).getIdentity()).data!;
    expect(got.time_format).toBe(enums.TimeFormat.TwentyFourHour);
    expect(got.accounts?.[0]?.status).toBe("suspended");
    expect(Object.values(enums.AccountStatus)).not.toContain(got.accounts?.[0]?.status);
    expect(got.accounts?.[1]?.purpose).toBe(enums.AccountPurpose.Domains);
    expect(got.accounts?.[0]?.trial_ends_on).toBe("2024-02-29");
    expect(JSON.parse(JSON.stringify(got))).toEqual(identity);
  });

  it("reads timestamps as the strings HEY sent, offset and fraction kept", async () => {
    const body = {
      "Calendar::Event": [
        {
          id: 702,
          type: "Calendar::Event",
          starts_at: "2026-08-03T15:00:00.000Z",
          ends_at: "2026-08-03T21:30:00.5+05:30",
          attendance_status: "counter_proposed",
          attendances: [{ id: 1, status: "accepted" }],
        },
      ],
    };
    const got = (await client(body).getCalendarRecordings({ path: { calendarId: 456 }, query: { starts_on: "2026-08-01", ends_on: "2026-08-31" } })).data as OperationData<"GetCalendarRecordings">;
    const event = (got as Record<string, Record<string, unknown>[]>)["Calendar::Event"]![0]!;
    expect(event.starts_at).toBe("2026-08-03T15:00:00.000Z");
    expect(event.ends_at).toBe("2026-08-03T21:30:00.5+05:30");
    expect(event.attendance_status).toBe("counter_proposed");
    expect(JSON.parse(JSON.stringify(got))).toEqual(body);
  });
});
