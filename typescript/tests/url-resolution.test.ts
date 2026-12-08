import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { HeyClient, HeyError, type ResolvedUrl } from "../src/index.js";
import { RESOURCE_ROUTES } from "../src/resource-routes.gen.js";
import { parseJSON } from "../src/security.js";

// The URL resolver's shared conformance vectors (docs/url-resolution.md "Conformance"), read as
// the SDK reads JSON: an id past 2^53 - 1 is a bigint, not a rounded number.
type Vectors = {
  config: { base_url: string };
  cases: {
    name: string;
    url: string;
    origins?: string[];
    expect: {
      error?: string;
      outcome?: string;
      kind?: string;
      operation?: string;
      params?: { name: string; value: number | bigint | string }[];
      anchor?: number | bigint;
    };
  }[];
};
const vectorsPath = new URL(
  "../../conformance/vectors/url-resolution.json",
  import.meta.url,
);
const vectors = parseJSON(readFileSync(vectorsPath, "utf8")) as Vectors;
const client = new HeyClient({
  token: "test",
  baseUrl: vectors.config.base_url,
});

function usageError(fn: () => unknown): HeyError {
  try {
    fn();
  } catch (error) {
    expect(error).toBeInstanceOf(HeyError);
    expect((error as HeyError).code).toBe("usage");
    return error as HeyError;
  }
  throw new Error("expected a usage error, got none");
}

describe("resolveUrl conformance vectors", () => {
  it("loads every case", () => {
    expect(vectors.cases.length).toBeGreaterThan(200);
  });
  for (const c of vectors.cases) {
    it(c.name, () => {
      const call = () =>
        client.resolveUrl(
          c.url,
          c.origins ? { origins: c.origins } : undefined,
        );
      if (c.expect.error) {
        expect(c.expect.error).toBe("usage");
        usageError(call);
        return;
      }
      const want: ResolvedUrl =
        c.expect.outcome === "resource"
          ? {
              outcome: "resource",
              resource: {
                kind: c.expect.kind as never,
                operation: c.expect.operation!,
                params: c.expect.params ?? [],
                ...(c.expect.anchor === undefined
                  ? {}
                  : { anchor: c.expect.anchor }),
              },
            }
          : ({ outcome: c.expect.outcome } as ResolvedUrl);
      expect(call()).toStrictEqual(want);
    });
  }
});

describe("resolveUrl", () => {
  // Every kind in the table is reachable by at least one vector, so a kind added without one
  // fails here rather than ships untested.
  it("has a vector for every kind", () => {
    const covered = new Set(vectors.cases.map((c) => c.expect.kind));
    expect(
      RESOURCE_ROUTES.filter((r) => !covered.has(r.kind)).map((r) => r.kind),
    ).toEqual([]);
  });

  it("accepts a plain-http local base URL and only it", () => {
    const local = new HeyClient({
      token: "test",
      baseUrl: "http://localhost:3000",
    });
    expect(
      local.resolveUrl("http://localhost:3000/topics/1000008#__entry_1000011"),
    ).toStrictEqual({
      outcome: "resource",
      resource: {
        kind: "Topic",
        operation: "GetTopic",
        params: [{ name: "topicId", value: 1000008 }],
        anchor: 1000011,
      },
    });
    expect(
      local.resolveUrl("https://app.hey.com/topics/1000008"),
    ).toStrictEqual({
      outcome: "foreign",
    });
  });

  it("returns an id past 2^53 - 1 as a bigint, exactly", () => {
    const got = client.resolveUrl(
      "https://app.hey.com/topics/9007199254740993#__entry_9223372036854775807",
    );
    expect(got).toStrictEqual({
      outcome: "resource",
      resource: {
        kind: "Topic",
        operation: "GetTopic",
        params: [{ name: "topicId", value: 9007199254740993n }],
        anchor: 9223372036854775807n,
      },
    });
    expect(
      client.resolveUrl("https://app.hey.com/topics/9007199254740991"),
    ).toMatchObject({ resource: { params: [{ value: 9007199254740991 }] } });
  });

  it("returns dates as strings and ids as numbers", () => {
    const got = client.resolveUrl(
      "https://app.hey.com/calendar/days/2026-12-08/journal_entry",
    );
    expect(got.outcome === "resource" && got.resource.params).toStrictEqual([
      { name: "day", value: "2026-12-08" },
    ]);
  });

  // The shared vectors cover 4-year leaps only; these hold the century rule.
  it("applies the Gregorian century leap rule", () => {
    const day = (d: string) =>
      client.resolveUrl(`https://app.hey.com/calendar/days/${d}`).outcome;
    expect(day("2000-02-29")).toBe("resource");
    expect(day("1600-02-29")).toBe("resource");
    expect(day("1900-02-29")).toBe("unrecognized");
    expect(day("2100-02-29")).toBe("unrecognized");
    expect(day("0004-02-29")).toBe("resource");
  });

  it("accepts the base origin as configured and as the transport normalized it", () => {
    const local = new HeyClient({
      token: "test",
      baseUrl: "http://127.1:3000",
    });
    for (const url of [
      "http://127.1:3000/topics/42",
      "http://127.0.0.1:3000/topics/42",
    ])
      expect(local.resolveUrl(url).outcome).toBe("resource");
    expect(local.resolveUrl("http://127.0.0.2:3000/topics/42").outcome).toBe(
      "foreign",
    );
  });

  it("refuses null options or origins with the usage error, before reading the URL", () => {
    usageError(() => client.resolveUrl("broken", null as never));
    usageError(() => client.resolveUrl("broken", { origins: null as never }));
    usageError(() => client.resolveUrl("broken", "x" as never));
    expect(client.resolveUrl("broken", {}).outcome).toBe("invalid");
    expect(client.resolveUrl("broken").outcome).toBe("invalid");
  });

  it("refuses a non-string origin with the usage error", () => {
    usageError(() =>
      client.resolveUrl("https://app.hey.com/", { origins: [42 as never] }),
    );
  });

  it("keeps an account-scoped client's base URL", async () => {
    const fetch = async () =>
      new Response(JSON.stringify({ accounts: [{ id: 7, status: "active" }] }));
    const root = new HeyClient({
      token: "test",
      baseUrl: "http://localhost:3000",
      fetch,
    });
    const scoped = await root.forAccount(7);
    expect(scoped.resolveUrl("http://localhost:3000/imbox").outcome).toBe(
      "resource",
    );
  });
});
