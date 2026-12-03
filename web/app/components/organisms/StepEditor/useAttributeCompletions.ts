import React from "react";
import { useSchemas, useSteps } from "@/app/store/flowStore";
import { attributeNames } from "@/app/components/organisms/SchemaManager/schemaManagerUtils";
import {
  stepAttributeCompletions,
  stepFieldSchemas,
} from "@/utils/scriptCompletions";
import type { Attribute } from "./stepEditorUtils";

export const useAttributeCompletions = (attributes: Attribute[]) => {
  const steps = useSteps();
  const schemas = useSchemas();
  const predicateCompletions = React.useMemo(
    () => stepAttributeCompletions(attributes, false),
    [attributes]
  );
  const scriptCompletions = React.useMemo(
    () => stepAttributeCompletions(attributes, true),
    [attributes]
  );
  const fieldSchemas = React.useMemo(
    () => stepFieldSchemas(attributes, schemas),
    [attributes, schemas]
  );
  // Names the catalog knows that this Step does not declare yet
  const nameSuggestions = React.useMemo(() => {
    const declared = new Set(attributes.map((attr) => attr.name.trim()));
    const known = new Set([
      ...attributeNames(steps),
      ...schemas.map((schema) => schema.name),
    ]);
    return [...known].filter((name) => !declared.has(name)).sort();
  }, [attributes, schemas, steps]);
  return {
    predicateCompletions,
    scriptCompletions,
    fieldSchemas,
    nameSuggestions,
  };
};
