import React from "react";
import { Step } from "@/app/api";
import CodePreview from "@/app/components/atoms/CodePreview";
import Tooltip from "@/app/components/atoms/Tooltip";
import TooltipSection from "@/app/components/atoms/TooltipSection";
import styles from "./StepPredicate.module.css";
import { formatScriptPreview } from "@/utils/stepFooterUtils";
import { useT } from "@/app/i18n";

interface StepPredicateProps {
  step: Step;
}

const StepPredicate: React.FC<StepPredicateProps> = ({ step }) => {
  const t = useT();

  if (!step.predicate) {
    return null;
  }

  const inline = formatScriptPreview(
    step.predicate.source,
    step.predicate.language
  );

  return (
    <div className={`${styles.argsSection} step-args-section`}>
      <Tooltip
        trigger={
          <div className={styles.content}>
            <div className={`${styles.code} predicate-code`}>{inline}</div>
          </div>
        }
      >
        <TooltipSection
          title={t("stepPredicate.title", {
            language: step.predicate.language,
          })}
        >
          <CodePreview code={step.predicate.source} />
        </TooltipSection>
      </Tooltip>
    </div>
  );
};

export default StepPredicate;
