import React from "react";
import ComboInput from "@/app/components/molecules/ComboInput";
import ScriptEditor from "@/app/components/molecules/ScriptEditor";
import TagList from "@/app/components/molecules/TagList";
import { useT } from "@/app/i18n";
import formStyles from "@/app/styles/components/form.module.css";
import styles from "@/app/styles/components/manager.module.css";
import { parseSchema, SchemaSteps, stepGroups } from "./schemaManagerUtils";
import { SchemaEditor } from "./useSchemaEditor";
import schemaStyles from "./SchemaManager.module.css";

interface SchemaStepTableProps {
  declaring: SchemaSteps;
}

const SchemaStepTable: React.FC<SchemaStepTableProps> = ({ declaring }) => {
  const t = useT();
  return (
    <table className={schemaStyles.steps}>
      <tbody>
        {stepGroups(t, declaring).map(({ label, tags }) => (
          <tr key={label}>
            <th scope="row">{label}</th>
            {tags.length > 0 ? (
              <td>
                <TagList items={tags} />
              </td>
            ) : (
              <td className={styles.note}>{t("schemaManager.stepsNone")}</td>
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
};

interface SchemaManagerFormProps {
  editor: SchemaEditor;
}

const SchemaManagerForm: React.FC<SchemaManagerFormProps> = ({ editor }) => {
  const t = useT();
  const { declaring, draft, editingName, patchDraft, untypedNames } = editor;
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
        <label className={styles.label}>{t("schemaManager.schemaLabel")}</label>
        <div className={schemaStyles.schemaEditor}>
          <ScriptEditor
            value={draft.schema}
            onChange={(schema) => patchDraft({ schema })}
            language="json"
          />
        </div>
        {!isSchemaValid && (
          <div className={styles.note}>{t("schemaManager.schemaInvalid")}</div>
        )}
      </div>

      <SchemaStepTable declaring={declaring} />
    </div>
  );
};

export default SchemaManagerForm;
