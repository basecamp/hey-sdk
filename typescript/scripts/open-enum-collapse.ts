/**
 * Reads openapi.json's open enums back as one enum (ported from basecamp-sdk's
 * typescript/scripts/open-enum-collapse.ts).
 *
 * openapi.json writes an open enum as `anyOf: [{type: string, enum: [...]},
 * {type: string}]` beside `x-hey-open-enum: true`, the form generators outside
 * this repo decode a new value with. The generator reads the document through a
 * collapse back to `{type, enum, x-hey-open-enum}` and widens each such enum
 * itself, so its output does not depend on which form the document uses. The
 * contract every language's collapse meets is spec/open-enum-collapse.json;
 * scripts/collapse-open-enums is Go's.
 */

type Schema = Record<string, unknown>;

export const OPEN_ENUM = "x-hey-open-enum";

function sameKeys(o: Schema, keys: string[]): boolean {
  const own = Object.keys(o).sort();
  return own.length === keys.length && [...keys].sort().every((k, i) => k === own[i]);
}

function isKnownBranch(b: unknown): b is { type: string; enum: unknown[] } {
  return (
    typeof b === "object" &&
    b !== null &&
    sameKeys(b as Schema, ["type", "enum"]) &&
    typeof (b as Schema).type === "string" &&
    Array.isArray((b as Schema).enum) &&
    ((b as Schema).enum as unknown[]).length > 0
  );
}

function isOpenBranch(b: unknown, type: string): boolean {
  return typeof b === "object" && b !== null && sameKeys(b as Schema, ["type"]) && (b as Schema).type === type;
}

function looksLikeWrapper(anyOf: unknown): boolean {
  return Array.isArray(anyOf) && anyOf.length === 2 && isKnownBranch(anyOf[0]) && isOpenBranch(anyOf[1], anyOf[0].type);
}

/** One schema: the collapsed form, or the schema itself when it is no open-enum wrapper. Throws on a malformed one. */
export function collapseOpenEnum(name: string, schema: Schema): Schema {
  if (schema[OPEN_ENUM] !== true) {
    if (looksLikeWrapper(schema.anyOf))
      throw new Error(`${name}: anyOf [enum, string] without ${OPEN_ENUM}: true; mark it open or write a closed enum`);
    return schema;
  }
  if (!("anyOf" in schema)) return schema;
  if ("enum" in schema || "type" in schema || !looksLikeWrapper(schema.anyOf))
    throw new Error(
      `${name}: ${OPEN_ENUM} wrapper must be exactly anyOf [{type, enum}, {type}] of one type, with no type or enum beside it`,
    );
  const [known] = schema.anyOf as [{ type: string; enum: unknown[] }, Schema];
  const out: Schema = { type: known.type };
  for (const [k, v] of Object.entries(schema)) if (k !== "anyOf" && k !== OPEN_ENUM) out[k] = v;
  out.enum = known.enum;
  out[OPEN_ENUM] = true;
  return out;
}

/** The document with every component open enum collapsed; the input is not modified. */
export function collapseOpenEnums<T extends { components?: { schemas?: Record<string, unknown> } }>(spec: T): T {
  const schemas = spec.components?.schemas;
  if (!schemas) return spec;
  const collapsed: Record<string, unknown> = {};
  for (const [name, schema] of Object.entries(schemas))
    collapsed[name] = typeof schema === "object" && schema !== null ? collapseOpenEnum(name, schema as Schema) : schema;
  return { ...spec, components: { ...spec.components, schemas: collapsed } };
}
