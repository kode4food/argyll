import React from "react";
import { type ArgType } from "@/utils/iconRegistry";
import { type AttributeModifier, getModifierTitleKey } from "@/utils/stepUtils";
import CodePreview from "@/app/components/atoms/CodePreview";
import CollectIcon from "@/app/components/atoms/CollectIcon";
import Tooltip from "@/app/components/atoms/Tooltip";
import TooltipSection from "@/app/components/atoms/TooltipSection";
import styles from "./StepAttributesSection.module.css";

interface ArgModifiersProps {
  modifiers: AttributeModifier[];
  t: (key: string, vars?: Record<string, string | number>) => string;
}

export const ARG_TYPE_TITLE_KEY: Record<ArgType, string> = {
  required: "attribute.roleRequired",
  optional: "attribute.roleOptional",
  const: "attribute.roleConst",
  meta: "attribute.roleMeta",
  feed: "attribute.roleFeed",
  output: "attribute.roleOutput",
  metric: "attribute.roleMetric",
};

const ArgModifiers: React.FC<ArgModifiersProps> = ({ modifiers, t }) => (
  <>
    {modifiers.map((mod, i) => {
      if (mod.kind === "match") {
        return (
          <Tooltip
            key={i}
            trigger={
              <span>
                <mod.Icon className={styles.argModifierIcon} />
              </span>
            }
          >
            <TooltipSection
              title={t("attribute.modifierMatchTitle", {
                language: mod.script.language,
              })}
            >
              <CodePreview code={mod.script.source} />
            </TooltipSection>
          </Tooltip>
        );
      }

      if (mod.kind === "collect") {
        return (
          <CollectIcon
            key={i}
            collect={mod.collect}
            className={styles.argModifierCollect}
            title={t(getModifierTitleKey(mod))}
          />
        );
      }

      return (
        <span key={i} title={t(getModifierTitleKey(mod))}>
          <mod.Icon className={styles.argModifierIcon} />
        </span>
      );
    })}
  </>
);

export default ArgModifiers;
