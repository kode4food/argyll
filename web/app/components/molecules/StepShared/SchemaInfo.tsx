import React from "react";
import Tooltip from "@/app/components/atoms/Tooltip";
import { useT } from "@/app/i18n";
import { useAttributeSchema } from "@/app/store/flowStore";
import { IconInfo } from "@/utils/iconRegistry";
import SchemaTooltipSection from "./SchemaTooltipSection";
import styles from "./StepAttributesSection.module.css";

interface SchemaInfoProps {
  name: string;
  className?: string;
  iconClassName?: string;
}

const SchemaInfo: React.FC<SchemaInfoProps> = ({
  name,
  className,
  iconClassName = styles.argModifierIcon,
}) => {
  const t = useT();
  const schema = useAttributeSchema(name);
  if (schema === undefined) {
    return null;
  }
  return (
    <Tooltip
      trigger={
        <span
          className={className}
          role="img"
          aria-label={t("schemaManager.schemaLabel")}
        >
          <IconInfo className={iconClassName} />
        </span>
      }
    >
      <SchemaTooltipSection schema={schema} />
    </Tooltip>
  );
};

export default SchemaInfo;
