import { AttributeRole, Schema, Step } from "@/app/api";
import type { TagListItem } from "@/app/components/molecules/TagList";
import type { useT } from "@/app/i18n";

export interface SchemaSteps {
  producers: Step[];
  consumers: Step[];
}

export interface StepGroup {
  label: string;
  tags: TagListItem[];
}

// The roles of Steps that write an Attribute's values
const PRODUCED_ROLES = new Set([AttributeRole.Output, AttributeRole.Metric]);

export interface SchemaDraft {
  name: string;
  schema: string;
}

const DEFAULT_SCHEMA = '{\n  "type": "string"\n}';

export const emptyDraft = (): SchemaDraft => ({
  name: "",
  schema: DEFAULT_SCHEMA,
});

export const toDraft = (schema: Schema): SchemaDraft => ({
  name: schema.name,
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

export const toSchema = (draft: SchemaDraft): Schema => ({
  name: draft.name.trim(),
  schema: parseSchema(draft.schema)?.value ?? {},
});

// The description keyword of a JSON Schema document, when it holds text
export const schemaDescription = (schema: unknown): string | undefined => {
  const desc = (schema as { description?: unknown } | null)?.description;
  return typeof desc === "string" ? desc : undefined;
};

// A Step without Attributes arrives with null in their place
const declaredNames = (step: Step): string[] =>
  Object.keys(step.attributes ?? {});

// Every Attribute name the registered Steps declare, sorted
export const attributeNames = (steps: Step[]): string[] =>
  [...new Set(steps.flatMap(declaredNames))].sort();

// The producers and the consumers of a name, each as tags under its label
export const stepGroups = (
  t: ReturnType<typeof useT>,
  declaring: SchemaSteps
): StepGroup[] => [
  {
    label: t("schemaManager.producersLabel"),
    tags: declaring.producers.map(stepTag),
  },
  {
    label: t("schemaManager.consumersLabel"),
    tags: declaring.consumers.map(stepTag),
  },
];

const stepTag = (step: Step): TagListItem => ({
  id: step.id,
  label: step.name,
});

// The Steps that declare an Attribute name, sorted by name, as the ones that
// produce its values and the ones that consume them
export const schemaSteps = (steps: Step[], name: string): SchemaSteps => {
  const declaring = steps
    .filter((step) => declaredNames(step).includes(name))
    .sort((a, b) => a.name.localeCompare(b.name));
  const produces = (step: Step) =>
    PRODUCED_ROLES.has(step.attributes[name].role);
  return {
    producers: declaring.filter(produces),
    consumers: declaring.filter((step) => !produces(step)),
  };
};
