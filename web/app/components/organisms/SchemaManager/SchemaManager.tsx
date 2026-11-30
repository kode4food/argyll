import React from "react";
import ComboInput from "@/app/components/molecules/ComboInput";
import Modal from "@/app/components/molecules/Modal";
import ScriptEditor from "@/app/components/molecules/ScriptEditor";
import { useT } from "@/app/i18n";
import formStyles from "@/app/styles/components/form.module.css";
import styles from "@/app/styles/components/manager.module.css";
import { parseSchema } from "./schemaManagerUtils";
import { SchemaEditor, useSchemaEditor } from "./useSchemaEditor";
import schemaStyles from "./SchemaManager.module.css";

interface SchemaManagerProps {
  isOpen: boolean;
  onClose: () => void;
}

const titleKey = (isEditing: boolean, editingName: string | null): string => {
  if (!isEditing) return "schemaManager.title";
  return editingName
    ? "schemaManager.updateTitle"
    : "schemaManager.createTitle";
};

interface SchemaManagerFooterProps {
  editor: SchemaEditor;
}

const SchemaManagerFooter: React.FC<SchemaManagerFooterProps> = ({
  editor,
}) => {
  const t = useT();
  const { canSave, editingName, handleClose, isDirty, isEditing, isSaving } =
    editor;

  if (!isEditing) {
    return (
      <>
        <button
          autoFocus
          type="button"
          className={styles.buttonPrimary}
          onClick={() => editor.openEditor()}
        >
          {t("schemaManager.new")}
        </button>
        <button type="button" className={styles.button} onClick={handleClose}>
          {t("schemaManager.close")}
        </button>
      </>
    );
  }

  return (
    <>
      {editingName && (
        <button
          type="button"
          className={styles.buttonDanger}
          onClick={() => void editor.handleDelete()}
          disabled={isSaving}
        >
          {t("schemaManager.delete")}
        </button>
      )}
      <div className={styles.footerActions}>
        <button type="button" className={styles.button} onClick={handleClose}>
          {isDirty ? t("schemaManager.cancel") : t("schemaManager.close")}
        </button>
        <button
          type="button"
          className={styles.buttonPrimary}
          onClick={() => void editor.handleSave()}
          disabled={!canSave}
        >
          {t("schemaManager.save")}
        </button>
      </div>
    </>
  );
};

interface SchemaManagerFormProps {
  editor: SchemaEditor;
}

const SchemaManagerForm: React.FC<SchemaManagerFormProps> = ({ editor }) => {
  const t = useT();
  const { consumers, draft, editingName, patchDraft, untypedNames } = editor;
  const isSchemaValid = parseSchema(draft.schema) !== null;

  return (
    <div className={styles.detail}>
      <div
        className={`${styles.field} ${editingName ? formStyles.disabledField : ""}`}
      >
        <label className={styles.label}>{t("schemaManager.nameLabel")}</label>
        {editingName ? (
          <input
            type="text"
            className={styles.input}
            value={draft.name}
            aria-label={t("schemaManager.nameLabel")}
            disabled
          />
        ) : (
          <ComboInput
            ariaLabel={t("schemaManager.nameLabel")}
            value={draft.name}
            onChange={(name) => patchDraft({ name })}
            placeholder={t("schemaManager.namePlaceholder")}
            suggestions={untypedNames}
          />
        )}
      </div>

      <div className={styles.field}>
        <label className={styles.label}>
          {t("schemaManager.descriptionLabel")}
        </label>
        <input
          type="text"
          className={styles.input}
          value={draft.description}
          onChange={(e) => patchDraft({ description: e.target.value })}
          placeholder={t("schemaManager.descriptionPlaceholder")}
        />
      </div>

      <div className={styles.field}>
        <label className={styles.label}>{t("schemaManager.schemaLabel")}</label>
        <div className={schemaStyles.schemaEditor}>
          <ScriptEditor
            value={draft.schema}
            onChange={(schema) => patchDraft({ schema })}
            language="json"
          />
        </div>
        <div className={styles.note}>
          {isSchemaValid
            ? t("schemaManager.schemaHint")
            : t("schemaManager.schemaInvalid")}
        </div>
      </div>

      <div className={styles.field}>
        <label className={styles.label}>
          {t("schemaManager.consumersLabel")}
        </label>
        {consumers.length === 0 ? (
          <div className={styles.note}>{t("schemaManager.consumersEmpty")}</div>
        ) : (
          <ul className={schemaStyles.consumers}>
            {consumers.map((step) => (
              <li key={step.id} className={schemaStyles.consumer}>
                {step.name}
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
};

const SchemaManager: React.FC<SchemaManagerProps> = ({ isOpen, onClose }) => {
  const t = useT();
  const editor = useSchemaEditor(onClose);
  const { editingName, error, isEditing, schemas } = editor;

  return (
    <Modal
      isOpen={isOpen}
      onClose={editor.handleClose}
      title={t(titleKey(isEditing, editingName))}
      width={760}
      footer={<SchemaManagerFooter editor={editor} />}
    >
      <div className={isEditing ? styles.editor : styles.list}>
        {isEditing ? (
          <SchemaManagerForm editor={editor} />
        ) : schemas.length === 0 ? (
          <div className={styles.empty}>{t("schemaManager.empty")}</div>
        ) : (
          schemas.map((schema) => (
            <button
              key={schema.name}
              type="button"
              className={styles.listItem}
              onClick={() => editor.openEditor(schema)}
            >
              <span>{schema.name}</span>
              {schema.description && (
                <span className={styles.listItemId}>{schema.description}</span>
              )}
            </button>
          ))
        )}
        {error && <div className={styles.error}>{error}</div>}
      </div>
    </Modal>
  );
};

export default SchemaManager;
