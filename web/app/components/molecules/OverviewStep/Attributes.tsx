import React from "react";
import { Step, AttributeRole } from "@/app/api";
import { useT } from "@/app/i18n";
import { getArgIcon } from "@/utils/iconRegistry";
import {
  getAttributeModifiers,
  getSortedAttributes,
  getSpecPreview,
  ROLE_ARG_TYPE,
} from "@/utils/stepUtils";
import ArgModifiers, {
  ARG_TYPE_TITLE_KEY,
} from "@/app/components/molecules/StepShared/ArgModifiers";
import SchemaInfo from "@/app/components/molecules/StepShared/SchemaInfo";
import styles from "@/app/components/molecules/StepShared/StepAttributesSection.module.css";

interface AttributesProps {
  step: Step;
  focusedAttributeName?: string | null;
}

const Attributes: React.FC<AttributesProps> = ({
  step,
  focusedAttributeName = null,
}) => {
  const t = useT();
  const unifiedArgs = getSortedAttributes(step.attributes || {}).map(
    ({ name, spec }) => ({
      name,
      argType: ROLE_ARG_TYPE[spec.role],
      modifiers: getAttributeModifiers(spec),
      preview: getSpecPreview(spec),
    })
  );

  if (unifiedArgs.length === 0) {
    return null;
  }

  return (
    <div
      className={`${styles.argsSection} step-args-section`}
      data-testid="step-args"
    >
      {unifiedArgs.map((arg) => {
        const { Icon, className } = getArgIcon(arg.argType);
        const key = `${arg.argType}-${arg.name}`;
        const isFocused = focusedAttributeName === arg.name;
        const focusDirectionClass = isFocused
          ? arg.argType === "output"
            ? styles.argItemFocusedOutput
            : styles.argItemFocusedInput
          : "";

        return (
          <div
            key={key}
            className={`${styles.argItem} ${
              isFocused ? styles.argItemFocused : ""
            } ${focusDirectionClass}`}
            data-arg-type={arg.argType}
            data-arg-name={arg.name}
          >
            <span className={styles.argName}>
              <span title={t(ARG_TYPE_TITLE_KEY[arg.argType])}>
                <Icon className={className} />
              </span>
              {arg.name}
              <ArgModifiers modifiers={arg.modifiers} t={t} />
              <SchemaInfo name={arg.name} />
            </span>
            {arg.preview && (
              <span className={styles.argPreview} title={arg.preview}>
                {arg.preview}
              </span>
            )}
          </div>
        );
      })}
    </div>
  );
};

export default React.memo(Attributes);
