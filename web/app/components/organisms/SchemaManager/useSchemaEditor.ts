import React from "react";
import { api, Schema } from "@/app/api";
import { useCatalogAction } from "@/app/hooks/useCatalogAction";
import { useSchemas, useSteps } from "@/app/store/flowStore";
import {
  attributeNames,
  emptyDraft,
  isDraftValid,
  SchemaDraft,
  schemaSteps,
  toDraft,
  toSchema,
} from "./schemaManagerUtils";

export type SchemaEditor = ReturnType<typeof useSchemaEditor>;

export const useSchemaEditor = (onClose: () => void) => {
  const schemas = useSchemas();
  const steps = useSteps();
  const [draft, setDraft] = React.useState<SchemaDraft>(emptyDraft);
  const [editingName, setEditingName] = React.useState<string | null>(null);
  const [isEditing, setEditing] = React.useState(false);
  const [initialData, setInitialData] = React.useState(() =>
    JSON.stringify(draft)
  );
  const isDirty = JSON.stringify(draft) !== initialData;
  const [error, setError] = React.useState<string | null>(null);
  const { isSaving, run } = useCatalogAction(setError);

  // Names the Steps declare that have no schema yet
  const untypedNames = React.useMemo(() => {
    const typed = new Set(schemas.map((s) => s.name));
    return attributeNames(steps).filter((name) => !typed.has(name));
  }, [schemas, steps]);

  const declaring = React.useMemo(
    () => schemaSteps(steps, draft.name.trim()),
    [steps, draft.name]
  );

  const clearEditor = () => {
    setDraft(emptyDraft());
    setEditingName(null);
    setError(null);
    setEditing(false);
  };

  const handleClose = () => {
    clearEditor();
    onClose();
  };

  const openEditor = (existing?: Schema) => {
    const nextDraft = existing ? toDraft(existing) : emptyDraft();
    setDraft(nextDraft);
    setInitialData(JSON.stringify(nextDraft));
    setEditingName(existing?.name ?? null);
    setError(null);
    setEditing(true);
  };

  const handleSave = async () => {
    const schema = toSchema(draft);
    const saved = await run(
      () =>
        editingName ? api.updateSchema(schema) : api.registerSchema(schema),
      "schemaManager.saveFailed"
    );
    if (saved) clearEditor();
  };

  const handleDelete = async () => {
    if (!editingName) return;
    const deleted = await run(
      () => api.unregisterSchema(editingName),
      "schemaManager.deleteFailed"
    );
    if (deleted) clearEditor();
  };

  const patchDraft = (patch: Partial<SchemaDraft>) => {
    setDraft((current) => ({ ...current, ...patch }));
  };

  return {
    canSave: !isSaving && isDraftValid(draft) && isDirty,
    declaring,
    draft,
    editingName,
    error,
    handleClose,
    handleDelete,
    handleSave,
    isDirty,
    isEditing,
    isSaving,
    openEditor,
    patchDraft,
    schemas,
    steps,
    untypedNames,
  };
};
