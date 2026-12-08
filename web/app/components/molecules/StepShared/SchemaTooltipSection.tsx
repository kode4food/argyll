import React from "react";
import TooltipSection from "@/app/components/atoms/TooltipSection";
import tooltipStyles from "@/app/components/atoms/TooltipSection/TooltipSection.module.css";
import { useT } from "@/app/i18n";
import { formatJSON } from "@/utils/jsonUtils";
import { formatScriptForTooltip } from "@/utils/stepFooterUtils";

const SCHEMA_PREVIEW_LINES = 10;

interface SchemaTooltipSectionProps {
  schema: unknown;
}

const SchemaTooltipSection: React.FC<SchemaTooltipSectionProps> = ({
  schema,
}) => {
  const t = useT();
  const { preview, lineCount } = formatScriptForTooltip(
    formatJSON(schema),
    SCHEMA_PREVIEW_LINES
  );
  return (
    <TooltipSection title={t("schemaManager.schemaLabel")}>
      <div className={tooltipStyles.valueCode}>
        {preview}
        {lineCount > SCHEMA_PREVIEW_LINES && (
          <div className={tooltipStyles.codeMore}>
            {t("stepPredicate.moreLines", {
              count: lineCount - SCHEMA_PREVIEW_LINES,
            })}
          </div>
        )}
      </div>
    </TooltipSection>
  );
};

export default SchemaTooltipSection;
