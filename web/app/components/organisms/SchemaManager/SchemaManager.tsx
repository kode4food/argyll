import React from "react";
import ManagerListItem from "@/app/components/molecules/ManagerListItem";
import Modal from "@/app/components/molecules/Modal";
import TagList from "@/app/components/molecules/TagList";
import { useT } from "@/app/i18n";
import styles from "@/app/styles/components/manager.module.css";
import {
  schemaDescription,
  SchemaSteps,
  schemaSteps,
  stepGroups,
} from "./schemaManagerUtils";
import SchemaManagerForm from "./SchemaManagerForm";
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

// The non-empty Step groups of a name, one after the other on one line
const stepLine = (
  t: ReturnType<typeof useT>,
  declaring: SchemaSteps
): React.ReactNode => {
  const groups = stepGroups(t, declaring).filter(({ tags }) => tags.length);
  if (groups.length === 0) return undefined;
  return groups.map(({ label, tags }) => (
    <span key={label} className={schemaStyles.stepGroup}>
      {label} <TagList items={tags} />
    </span>
  ));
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

const SchemaManager: React.FC<SchemaManagerProps> = ({ isOpen, onClose }) => {
  const t = useT();
  const editor = useSchemaEditor(onClose);
  const { editingName, error, isEditing, schemas, steps } = editor;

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
            <ManagerListItem
              key={schema.name}
              name={schema.name}
              id={schemaDescription(schema.schema)}
              description={stepLine(t, schemaSteps(steps, schema.name))}
              onClick={() => editor.openEditor(schema)}
            />
          ))
        )}
        {error && <div className={styles.error}>{error}</div>}
      </div>
    </Modal>
  );
};

export default SchemaManager;
