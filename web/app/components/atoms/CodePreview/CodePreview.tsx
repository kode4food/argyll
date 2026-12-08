import React from "react";
import tooltipStyles from "@/app/components/atoms/TooltipSection/TooltipSection.module.css";
import { useT } from "@/app/i18n";

export const previewLines = (code: string, maxLines: number) => {
  const lines = code.split("\n");
  return {
    preview: lines.slice(0, maxLines).join("\n"),
    lineCount: lines.length,
  };
};

interface CodePreviewProps {
  code: string;
  maxLines?: number;
}

const CodePreview: React.FC<CodePreviewProps> = ({ code, maxLines = 5 }) => {
  const t = useT();
  const { preview, lineCount } = previewLines(code, maxLines);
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
