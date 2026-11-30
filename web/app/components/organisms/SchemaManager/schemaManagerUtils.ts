import { Schema, Step } from "@/app/api";

export interface SchemaDraft {
  name: string;
  description: string;
  schema: string;
}

const DEFAULT_SCHEMA = '{\n  "type": "string"\n}';

export const emptyDraft = (): SchemaDraft => ({
  name: "",
  description: "",
  schema: DEFAULT_SCHEMA,
});

export const toDraft = (schema: Schema): SchemaDraft => ({
  name: schema.name,
  description: schema.description ?? "",
  schema: JSON.stringify(schema.schema, null, 2),
});

// A JSON Schema document is an object or a Boolean
export const parseSchema = (text: string): { value: unknown } | null => {
  try {
    const value = JSON.parse(text);
    const isSchema =
      typeof value === "boolean" ||
      (typeof value === "object" && value !== null && !Array.isArray(value));
    return isSchema ? { value } : null;
  } catch {
    return null;
  }
};

export const isDraftValid = (draft: SchemaDraft): boolean =>
  draft.name.trim() !== "" && parseSchema(draft.schema) !== null;

export const toSchema = (draft: SchemaDraft): Schema => {
  const description = draft.description.trim();
  return {
    name: draft.name.trim(),
    ...(description && { description }),
    schema: parseSchema(draft.schema)?.value ?? {},
  };
};

// A Step without Attributes arrives with null in their place
const declaredNames = (step: Step): string[] =>
  Object.keys(step.attributes ?? {});

// Every Attribute name the registered Steps declare, sorted
export const attributeNames = (steps: Step[]): string[] =>
  [...new Set(steps.flatMap(declaredNames))].sort();

// The Steps that declare an Attribute name, sorted by name
export const schemaConsumers = (steps: Step[], name: string): Step[] =>
  steps
    .filter((step) => declaredNames(step).includes(name))
    .sort((a, b) => a.name.localeCompare(b.name));
