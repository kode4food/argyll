import { SCRIPT_LANGUAGE_ARGYLL, type Schema, type Step } from "@/app/api";

interface AttributeCompletion {
  name: string;
  role: string;
  mappingName?: string;
  collect?: string;
  forEach?: boolean;
  mappingScript?: string;
}

type JsonSchema = Record<string, unknown>;

const TYPED_ROLES = new Set(["required", "optional", "const"]);
const COLLECTED = new Set(["some", "all", "none"]);
const SUBSCHEMA_KEYS = ["allOf", "anyOf", "oneOf"];

// attribute names come from Step authors, so only the engine's own field
// names are safe as bare dot segments
const ARGYLL_DOT_NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;

const path = (language: string, parts: string[]): string => {
  if (language !== SCRIPT_LANGUAGE_ARGYLL) {
    return `value${parts.map((part) => `[${JSON.stringify(part)}]`).join("")}`;
  }
  return `value${parts
    .map((part) =>
      ARGYLL_DOT_NAME.test(part) ? `.${part}` : `[${JSON.stringify(part)}]`
    )
    .join("")}`;
};

const completionName = (attr: AttributeCompletion): string =>
  attr.mappingName?.trim() || attr.name.trim();

export const stepAttributeCompletions = (
  attributes: AttributeCompletion[],
  includeOutputs: boolean
): string[] => [
  ...new Set(
    attributes
      .filter((attr) => includeOutputs || attr.role !== "output")
      .map(completionName)
      .filter(Boolean)
  ),
];

// a script reads a typed input as its Schema describes only when it arrives
// as one value: collected arrays and selector output have other shapes
const readsSchemaValue = (attr: AttributeCompletion): boolean =>
  TYPED_ROLES.has(attr.role) &&
  !attr.mappingScript?.trim() &&
  (attr.forEach || !COLLECTED.has(attr.collect ?? "first"));

export const stepFieldSchemas = (
  attributes: AttributeCompletion[],
  schemas: Schema[]
): Record<string, unknown> => {
  const byName = new Map(schemas.map((s) => [s.name, s.schema]));
  return Object.fromEntries(
    attributes
      .filter((attr) => readsSchemaValue(attr) && byName.has(attr.name.trim()))
      .map((attr) => [completionName(attr), byName.get(attr.name.trim())])
  );
};

export const namedFieldSchemas = (
  names: string[],
  schemas: Schema[]
): Record<string, unknown> =>
  Object.fromEntries(
    schemas
      .filter((schema) => names.includes(schema.name))
      .map((schema) => [schema.name, schema.schema])
  );

const isSchema = (value: unknown): value is JsonSchema =>
  typeof value === "object" && value !== null && !Array.isArray(value);

const decodePointer = (token: string): string =>
  decodeURIComponent(token).replaceAll("~1", "/").replaceAll("~0", "~");

// references resolve within the same document, as the engine requires
const resolveRef = (root: unknown, ref: string): unknown =>
  ref.startsWith("#")
    ? ref
        .slice(1)
        .split("/")
        .slice(1)
        .map(decodePointer)
        .reduce<unknown>(
          (node, key) => (isSchema(node) ? node[key] : undefined),
          root
        )
    : undefined;

const branches = (
  root: unknown,
  node: unknown,
  seen: Set<unknown>
): JsonSchema[] => {
  if (!isSchema(node) || seen.has(node)) return [];
  seen.add(node);
  const refs =
    typeof node.$ref === "string"
      ? branches(root, resolveRef(root, node.$ref), seen)
      : [];
  const subschemas = SUBSCHEMA_KEYS.flatMap((key) => {
    const list = node[key];
    return Array.isArray(list)
      ? list.flatMap((sub) => branches(root, sub, seen))
      : [];
  });
  return [node, ...refs, ...subschemas];
};

const propertiesOf = (root: unknown, node: unknown): JsonSchema[] =>
  branches(root, node, new Set()).flatMap((branch) =>
    isSchema(branch.properties) ? [branch.properties] : []
  );

export const schemaFields = (
  root: unknown,
  path: readonly string[]
): string[] => {
  const nodes = path.reduce<unknown[]>(
    (curr, key) =>
      curr.flatMap((node) =>
        propertiesOf(root, node)
          .map((props) => props[key])
          .filter((prop) => prop !== undefined)
      ),
    [root]
  );
  const fields = nodes.flatMap((node) =>
    propertiesOf(root, node).flatMap(Object.keys)
  );
  return [...new Set(fields)].filter((field) => ARGYLL_DOT_NAME.test(field));
};

export const spaceSelectorCompletions = (
  steps: Pick<Step, "attributes" | "tags">[],
  language: string
): string[] => {
  const tags = new Set<string>();
  const attributes = new Set<string>();
  steps.forEach((step) => {
    step.tags?.forEach((tag) => tags.add(tag));
    Object.keys(step.attributes).forEach((name) => attributes.add(name));
  });

  const paths = [["tags"], ["type"], ["handling"], ["attributes"]];
  [...attributes].sort().forEach((name) => {
    paths.push(
      ["attributes", name],
      ["attributes", name, "role"],
      ["attributes", name, "type"],
      ["attributes", name, "compensated"]
    );
  });
  const tagTest = (tag: string): string =>
    language === SCRIPT_LANGUAGE_ARGYLL
      ? `${JSON.stringify(tag)} in value.tags`
      : `has(value["tags"], ${JSON.stringify(tag)})`;

  return [
    ...paths.map((parts) => path(language, parts)),
    ...[...tags].sort().map(tagTest),
  ];
};
