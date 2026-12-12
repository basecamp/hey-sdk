// HEY adaptation of Basecamp's OpenAPI type, metadata and service generators.
// No account path stripping: HEY's explicit accountId labels are real route inputs.
import { readFile, writeFile, mkdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import openapiTS, { astToString, type OpenAPI3 } from "openapi-typescript";
import ts from "typescript";
import { OPEN_ENUM, collapseOpenEnums } from "./open-enum-collapse.js";

type Schema = {
  $ref?: string;
  type?: string;
  properties?: Record<string, Schema>;
  [key: string]: unknown;
};
type Operation = {
  operationId: string;
  description?: string;
  parameters?: Array<{
    name: string;
    in: string;
    required?: boolean;
    schema: Schema;
  }>;
  requestBody?: {
    required?: boolean;
    content: Record<string, { schema: Schema }>;
  };
  responses?: Record<
    string,
    { content?: Record<string, { schema: Schema }> }
  >;
  [key: string]: unknown;
};
export interface Spec {
  paths: Record<string, Record<string, Operation>>;
  components: { schemas: Record<string, Schema> };
}
/** The token scopes an operation's grant may carry, as the behavior model declares them. */
export interface TokenScope {
  any_of: { scopes: string[]; since?: string }[];
  requires: { scope: string; when: string }[];
  /** The one-line account of the above every SDK writes into the operation's docs. */
  summary: string;
}
export interface Behavior {
  operations: Record<
    string,
    {
      readonly: boolean;
      idempotent: boolean;
      unsigned?: boolean;
      token_scope?: TokenScope;
    }
  >;
  token_scopes?: {
    implications: Record<string, string[]>;
    write_capable: string[];
  };
}
/** The scope line for an operation HEY takes without credentials. */
export const UNSIGNED_SCOPE_LINE =
  "OAuth scope: none; HEY takes it without credentials.";
/**
 * The line an operation's docs carry about the token it needs: the behavior model's
 * summary, or for an unsigned operation that it needs none. A signed operation the model
 * gives no token_scope fails generation, as Go's merge-behavior-model does.
 */
export function tokenScopeLine(id: string, semantics: Behavior["operations"][string]): string {
  if (semantics.unsigned) return UNSIGNED_SCOPE_LINE;
  const summary = semantics.token_scope?.summary;
  if (!summary) throw new Error(`${id} is signed but has no token_scope in behavior-model.json`);
  return summary;
}
const banner =
  "// Generated from openapi.json and behavior-model.json. Do not edit.\n";
export function generateOperations(spec: Spec, behavior: Behavior) {
  const metadata: Record<string, unknown> = {};
  const methods: string[] = [];
  const schema = (s: Schema): Schema =>
    s.$ref ? spec.components.schemas[s.$ref.split("/").at(-1)!]! : s;
  for (const [path, item] of Object.entries(spec.paths)) {
    for (const [method, op] of Object.entries(item)) {
      if (
        !["get", "post", "put", "patch", "delete", "head", "options"].includes(
          method,
        )
      )
        continue;
      const id = op.operationId;
      if (!id || metadata[id] || !behavior.operations[id])
        throw new Error(`Missing/duplicate operation or behavior: ${id}`);
      const body = op.requestBody;
      const media = body ? Object.keys(body.content) : [];
      if (media.some((m) => m !== "application/json"))
        throw new Error(`Unsupported request media for ${id}: ${media}`);
      const properties = body
        ? schema(body.content["application/json"]!.schema).properties
        : undefined;
      const responseMedia = [
        ...new Set(
          Object.entries(op.responses ?? {})
            .filter(([status]) => /^2\d\d$/.test(status))
            .flatMap(([, response]) => Object.keys(response.content ?? {})),
        ),
      ];
      if (
        responseMedia.some(
          (mediaType) =>
            mediaType !== "application/json" && mediaType !== "text/html",
        )
      )
        throw new Error(`Unsupported response media for ${id}: ${responseMedia}`);
      if (responseMedia.includes("text/html") && responseMedia.length !== 1)
        throw new Error(`Ambiguous HTML response media for ${id}: ${responseMedia}`);
      metadata[id] = {
        method: method.toUpperCase(),
        path,
        parameters: (op.parameters ?? []).map((p) => ({
          name: p.name,
          in: p.in,
          required: !!p.required,
          type: p.schema.type,
        })),
        bodyRequired: !!body?.required,
        // The explicit override has the last word either way; short of one, the model's own
        // readonly or idempotent, and the verb when the model says neither, as every other
        // SDK's generator reads it.
        safe:
          (op["x-hey-idempotent"] as { natural?: boolean } | undefined)
            ?.natural ??
          (behavior.operations[id]!.readonly ||
            behavior.operations[id]!.idempotent ||
            ["get", "head", "put", "delete"].includes(method)),
        retry: op["x-hey-retry"],
        pagination: op["x-hey-pagination"],
        emptyOn: (op["x-hey-empty-on"] as { statusCodes: number[] } | undefined)
          ?.statusCodes,
        lenientSuccess: op["x-hey-lenient-success"] ? true : undefined,
        unsigned: op["x-hey-unsigned"] ? true : undefined,
        noRedirect: op["x-hey-no-redirect"] ? true : undefined,
        // A refusal modelled with RFC 6749's error_description beside its error is an OAuth
        // endpoint's: its error is a code the caller acts on, not a sentence.
        oauthErrors: Object.entries(op.responses ?? {}).some(
          ([status, response]) =>
            !/^2\d\d$/.test(status) &&
            Object.values(response.content ?? {}).some(
              (media) => !!schema(media.schema).properties?.error_description,
            ),
        )
          ? true
          : undefined,
        responseMediaType: responseMedia.includes("text/html")
          ? "text/html"
          : undefined,
        actingSender: !!properties?.acting_sender_id,
        actingUser: !!properties?.acting_user_id,
      };
      const required = body?.required || op.parameters?.some((p) => p.required);
      const name = id[0]!.toLowerCase() + id.slice(1);
      const description = `${op.description ?? id}\n\n${tokenScopeLine(id, behavior.operations[id]!)}`
        .replaceAll("*/", "* /")
        .split("\n")
        .map((line) => line.trimEnd())
        .map((line, i) => (i === 0 ? line : line ? `\n   * ${line}` : "\n   *"))
        .join("");
      methods.push(
        `  /** ${description} */\n  ${name}(input: OperationInput<${JSON.stringify(id)}>${required ? "" : " = {}"}, options?: RequestOptions): Promise<OperationResponse<${JSON.stringify(id)}>> {\n    return this.transport.execute(${JSON.stringify(id)}, input, options);\n  }`,
      );
    }
  }
  const ids = Object.keys(metadata).sort();
  if (
    JSON.stringify(ids) !==
    JSON.stringify(Object.keys(behavior.operations).sort())
  )
    throw new Error("Operation coverage differs from behavior model");
  const guards: string[] = [];
  for (const [name, s] of Object.entries(spec.components.schemas)) {
    const poly = s["x-hey-polymorphic"] as
      | {
          discriminator: string;
          variants: Record<string, string[]>;
          discriminatorValues?: Record<string, string[]>;
        }
      | undefined;
    if (!poly) continue;
    for (const key of Object.keys(poly.discriminatorValues ?? {}))
      if (!Object.hasOwn(poly.variants, key))
        throw new Error(`Unknown discriminator value variant ${name}.${key}`);
    for (const variant of Object.keys(poly.variants)) {
      const guardName = variant
        .split(/[^A-Za-z0-9]+/)
        .filter(Boolean)
        .map((part) => part[0]!.toUpperCase() + part.slice(1))
        .join("");
      if (guardName.length === 0)
        throw new Error(`Invalid discriminator variant ${name}.${variant}`);
      const values = poly.discriminatorValues?.[variant] ?? [variant];
      if (
        values.length === 0 ||
        !values.every((value) => typeof value === "string" && value.length > 0)
      )
        throw new Error(`Invalid discriminator values for ${name}.${variant}`);
      const narrowed = values.map((value) => JSON.stringify(value)).join(" | ");
      const checks = values
        .map(
          (value) =>
            `value[${JSON.stringify(poly.discriminator)}] === ${JSON.stringify(value)}`,
        )
        .join(" || ");
      guards.push(
        `export function is${name}${guardName}(value: components['schemas'][${JSON.stringify(name)}]): value is components['schemas'][${JSON.stringify(name)}] & { ${JSON.stringify(poly.discriminator)}: ${narrowed} } {\n  return ${checks};\n}`,
      );
    }
  }
  return {
    "operations.ts": `${banner}import type { OperationInput, OperationResponse, RequestOptions, Transport } from '../protocol.js';\n\nexport const operationMetadata = ${JSON.stringify(metadata, null, 2)} as const;\nexport type OperationName = keyof typeof operationMetadata;\n\nexport class GeneratedOperations {\n  constructor(protected transport: Transport) {}\n${methods.join("\n\n")}\n}\n`,
    "guards.ts": `${banner}import type { components } from './schema.js';\n${guards.join("\n\n")}\n`,
    "coverage.json":
      JSON.stringify({ generated: true, operations: ids }, null, 2) + "\n",
  };
}

// The transport sends the account filter expand-account-scope declares, so the marked
// parameter is neither an input type in schema.ts nor an accepted key in operations.ts.
function withoutAccountScope(spec: Spec): Spec {
  const copy = structuredClone(spec);
  for (const item of Object.values(copy.paths))
    for (const op of Object.values(item)) {
      if (!op.parameters) continue;
      op.parameters = op.parameters.filter((p) => !("x-hey-account-scope" in p));
      if (op.parameters.length === 0) delete op.parameters;
    }
  return copy;
}

/**
 * The key a known value is spelled as in enums.ts: words split at any run of
 * non-alphanumerics and at camel-case boundaries, each capitalized and joined
 * ("twenty_four_hour" -> TwentyFourHour), as basecamp-sdk spells its constants.
 */
export function enumKey(value: string): string {
  const words = value
    .replace(/([a-z\d])([A-Z])/g, "$1 $2")
    .replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2")
    .split(/[^A-Za-z0-9]+/)
    .filter(Boolean);
  const key = words.map((w) => w[0]!.toUpperCase() + w.slice(1).toLowerCase()).join("");
  return /^[A-Z]/.test(key) ? key : `V${key}`;
}

type EnumSchema = Schema & { enum?: unknown[]; description?: string };

/**
 * Every enum the document declares, after the collapse. Each must be an open string
 * enum: a value HEY adds after this SDK shipped reads and re-sends as the string HEY
 * sent, so a closed one has nothing to generate it as.
 */
export function openEnums(spec: Spec): [string, string[], EnumSchema][] {
  return Object.entries(spec.components.schemas)
    .filter(([, s]) => Array.isArray((s as EnumSchema).enum))
    .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
    .map(([name, s]) => {
      const schema = s as EnumSchema;
      if (schema[OPEN_ENUM] !== true)
        throw new Error(`Enum ${name} is not marked ${OPEN_ENUM}; every enum is open`);
      const values = schema.enum!;
      if (schema.type !== "string" || !values.every((v): v is string => typeof v === "string"))
        throw new Error(`Enum ${name}: only string enums are supported`);
      return [name, values, schema];
    });
}

/** enums.ts: an `as const` object of each open enum's known values beside a type of the same name. */
export function generateEnums(spec: Spec): string {
  const out = [
    banner.trimEnd(),
    "//",
    "// Known values of each open enum. The matching type admits any string: a value",
    "// HEY added after this SDK was built reads and re-sends as the string HEY sent.",
    "",
    "import type { components } from './schema.js';",
  ];
  for (const [name, values, schema] of openEnums(spec)) {
    const keys = values.map(enumKey);
    const dupes = keys.filter((k, i) => keys.indexOf(k) !== i);
    if (dupes.length > 0)
      throw new Error(`Enum ${name}: values spell the same key: ${[...new Set(dupes)].join(", ")}`);
    out.push("");
    if (schema.description) {
      out.push("/**");
      for (const line of schema.description.split("\n"))
        out.push(` * ${line.replaceAll("*/", "* /")}`.trimEnd());
      out.push(" */");
    }
    out.push(`export const ${name} = {`);
    values.forEach((v, i) => out.push(`  ${keys[i]}: ${JSON.stringify(v)},`));
    out.push("} as const;");
    out.push(`/** A known ${name} value, or one HEY added since: any string. */`);
    out.push(`export type ${name} = components["schemas"][${JSON.stringify(name)}];`);
  }
  return out.join("\n") + "\n";
}

export async function render(
  original: Spec,
  behavior: Behavior,
): Promise<Record<string, string>> {
  // Every reader below sees each open enum as one {type, enum, x-hey-open-enum}.
  const spec = withoutAccountScope(collapseOpenEnums(original));
  const open = openEnums(spec);
  let widened = 0;
  const ast = await openapiTS(spec as unknown as OpenAPI3, {
    transform(s) {
      // An open enum is its known values widened with (string & {}): any string is
      // assignable and read back unchanged, and an editor still completes the known ones.
      if ((s as Record<string, unknown>)[OPEN_ENUM] === true && Array.isArray(s.enum)) {
        widened++;
        return ts.factory.createUnionTypeNode([
          ...(s.enum as string[]).map((v) =>
            ts.factory.createLiteralTypeNode(ts.factory.createStringLiteral(v)),
          ),
          ts.factory.createParenthesizedType(
            ts.factory.createIntersectionTypeNode([
              ts.factory.createKeywordTypeNode(ts.SyntaxKind.StringKeyword),
              ts.factory.createTypeLiteralNode([]),
            ]),
          ),
        ]);
      }
      if (s.type === "integer" && s.format === "int64") {
        return ts.factory.createUnionTypeNode([
          ts.factory.createKeywordTypeNode(ts.SyntaxKind.NumberKeyword),
          ts.factory.createKeywordTypeNode(ts.SyntaxKind.BigIntKeyword),
        ]);
      }
    },
  });
  if (widened !== open.length)
    throw new Error(
      `Widened ${widened} open enums, but the document declares ${open.length}; each must be widened exactly once`,
    );
  return {
    "schema.ts": banner + astToString(ast),
    "enums.ts": generateEnums(spec),
    ...generateOperations(spec, behavior),
  };
}

export async function generate(check = false) {
  const root = new URL("../../", import.meta.url);
  const spec = JSON.parse(
    await readFile(new URL("openapi.json", root), "utf8"),
  ) as Spec;
  const behavior = JSON.parse(
    await readFile(new URL("behavior-model.json", root), "utf8"),
  ) as Behavior;
  const output = await render(spec, behavior);
  const directory = new URL("../src/generated/", import.meta.url);
  await mkdir(directory, { recursive: true });
  for (const [name, content] of Object.entries(output)) {
    const target = new URL(name, directory);
    const normalized = content.replace(/[ \t]+$/gm, "");
    if (check) {
      if ((await readFile(target, "utf8")) !== normalized)
        throw new Error(`Stale ${fileURLToPath(target)}; run make ts-generate`);
    } else await writeFile(target, normalized);
  }
  console.log(
    `${check ? "Verified" : "Generated"} ${Object.keys(behavior.operations).length} HEY operations, types, open enums, guards and coverage`,
  );
}
if (process.argv[1] === fileURLToPath(import.meta.url))
  await generate(process.argv.includes("--check"));
