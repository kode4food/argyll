import { render, screen } from "@testing-library/react";
import { t } from "@/app/testUtils/i18n";
import SchemaTooltipSection from "./SchemaTooltipSection";

describe("SchemaTooltipSection", () => {
  test("shows the schema as formatted JSON", () => {
    render(<SchemaTooltipSection schema={{ type: "string" }} />);

    expect(
      screen.getByText(t("schemaManager.schemaLabel") + ":")
    ).toBeInTheDocument();
    expect(screen.getByText(/"type": "string"/)).toBeInTheDocument();
  });

  test("cuts long schemas and counts the hidden lines", () => {
    const properties = Object.fromEntries(
      Array.from({ length: 40 }, (_, i) => [`field${i}`, true])
    );
    render(<SchemaTooltipSection schema={{ properties }} />);

    expect(screen.getByText(/"field7": true/)).toBeInTheDocument();
    expect(screen.queryByText(/"field8": true/)).not.toBeInTheDocument();
    expect(
      screen.getByText(t("stepPredicate.moreLines", { count: 34 }))
    ).toBeInTheDocument();
  });
});
