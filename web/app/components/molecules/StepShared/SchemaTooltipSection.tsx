import React from "react";
import CodePreview from "@/app/components/atoms/CodePreview";
import TooltipSection from "@/app/components/atoms/TooltipSection";
import { useT } from "@/app/i18n";
import { formatJSON } from "@/utils/jsonUtils";

const SCHEMA_PREVIEW_LINES = 10;

interface SchemaTooltipSectionProps {
  schema: unknown;
}

const SchemaTooltipSection: React.FC<SchemaTooltipSectionProps> = ({
  schema,
}) => {
  const t = useT();
  return (
    <TooltipSection title={t("schemaManager.schemaLabel")}>
      <CodePreview code={formatJSON(schema)} maxLines={SCHEMA_PREVIEW_LINES} />
    </TooltipSection>
  );
};

export default SchemaTooltipSection;
