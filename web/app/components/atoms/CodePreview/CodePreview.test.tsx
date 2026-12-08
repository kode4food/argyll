import { render, screen } from "@testing-library/react";
import { t } from "@/app/testUtils/i18n";
import CodePreview from "./CodePreview";

describe("CodePreview", () => {
  test("shows short code in full", () => {
    render(<CodePreview code={"a\nb"} />);

    expect(screen.getByText(/a\s+b/)).toBeInTheDocument();
    expect(
      screen.queryByText(t("codePreview.moreLines", { count: 0 }))
    ).not.toBeInTheDocument();
  });

  test("cuts long code and counts the hidden lines", () => {
    const code = Array.from({ length: 8 }, (_, i) => `line${i}`).join("\n");
    render(<CodePreview code={code} maxLines={3} />);

    expect(screen.getByText(/line2/)).toBeInTheDocument();
    expect(screen.queryByText(/line3/)).not.toBeInTheDocument();
    expect(
      screen.getByText(t("codePreview.moreLines", { count: 5 }))
    ).toBeInTheDocument();
  });
});
