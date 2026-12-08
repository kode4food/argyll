import React from "react";
import tooltipStyles from "@/app/components/atoms/TooltipSection/TooltipSection.module.css";
import { useT } from "@/app/i18n";
import { formatScriptForTooltip } from "@/utils/stepFooterUtils";

interface CodePreviewProps {
  code: string;
  maxLines?: number;
}

const CodePreview: React.FC<CodePreviewProps> = ({ code, maxLines = 5 }) => {
  const t = useT();
  const { preview, lineCount } = formatScriptForTooltip(code, maxLines);
  return (
    <div className={tooltipStyles.valueCode}>
      {preview}
      {lineCount > maxLines && (
        <div className={tooltipStyles.codeMore}>
          {t("codePreview.moreLines", { count: lineCount - maxLines })}
        </div>
      )}
    </div>
  );
};

export default CodePreview;
