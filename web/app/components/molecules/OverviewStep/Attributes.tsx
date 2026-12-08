import React from "react";
import { Step } from "@/app/api";
import Tooltip from "@/app/components/atoms/Tooltip";
import { useT } from "@/app/i18n";
import { useAttributeSchema } from "@/app/store/flowStore";
import { type ArgType, getArgIcon } from "@/utils/iconRegistry";
import {
  type AttributeModifier,
  getAttributeModifiers,
  getSortedAttributes,
  getSpecPreview,
  ROLE_ARG_TYPE,
} from "@/utils/stepUtils";
import ArgModifiers, {
  ARG_TYPE_TITLE_KEY,
} from "@/app/components/molecules/StepShared/ArgModifiers";
import SchemaTooltipSection from "@/app/components/molecules/StepShared/SchemaTooltipSection";
import styles from "@/app/components/molecules/StepShared/StepAttributesSection.module.css";

interface AttributesProps {
  step: Step;
  focusedAttributeName?: string | null;
}

interface AttributeItemProps {
  arg: {
    name: string;
    argType: ArgType;
    modifiers: AttributeModifier[];
    preview?: string;
  };
  isFocused: boolean;
}

const AttributeItem: React.FC<AttributeItemProps> = ({ arg, isFocused }) => {
  const t = useT();
  const schema = useAttributeSchema(arg.name);
  const { Icon, className } = getArgIcon(arg.argType);
  const focusDirectionClass = isFocused
    ? arg.argType === "output"
      ? styles.argItemFocusedOutput
      : styles.argItemFocusedInput
    : "";

  const argItem = (
    <div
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
      </span>
      {arg.preview && (
        <span className={styles.argPreview} title={arg.preview}>
          {arg.preview}
        </span>
      )}
    </div>
  );

  if (schema === undefined) {
    return argItem;
  }
  return (
    <Tooltip trigger={argItem}>
      <SchemaTooltipSection schema={schema} />
    </Tooltip>
  );
};

const Attributes: React.FC<AttributesProps> = ({
  step,
  focusedAttributeName = null,
}) => {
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
      {unifiedArgs.map((arg) => (
        <AttributeItem
          key={`${arg.argType}-${arg.name}`}
          arg={arg}
          isFocused={focusedAttributeName === arg.name}
        />
      ))}
    </div>
  );
};

export default React.memo(Attributes);
