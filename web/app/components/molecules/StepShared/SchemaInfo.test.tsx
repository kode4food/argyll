import { render, screen } from "@testing-library/react";
import { useFlowStore } from "@/app/store/flowStore";
import { t } from "@/app/testUtils/i18n";
import SchemaInfo from "./SchemaInfo";

describe("SchemaInfo", () => {
  afterEach(() => {
    useFlowStore.setState({ schemas: [] });
  });

  test("renders nothing for an untyped attribute", () => {
    const { container } = render(<SchemaInfo name="plain" />);

    expect(container).toBeEmptyDOMElement();
  });

  test("shows the schema as formatted JSON", () => {
    useFlowStore.setState({
      schemas: [{ name: "typed", schema: { type: "string" } }],
    });
    render(<SchemaInfo name="typed" />);

    expect(
      screen.getByText(t("schemaManager.schemaLabel") + ":")
    ).toBeInTheDocument();
    expect(screen.getByText(/"type": "string"/)).toBeInTheDocument();
  });

  test("cuts long schemas and counts the hidden lines", () => {
    const properties = Object.fromEntries(
      Array.from({ length: 40 }, (_, i) => [`field${i}`, true])
    );
    useFlowStore.setState({
      schemas: [{ name: "typed", schema: { properties } }],
    });
    render(<SchemaInfo name="typed" />);

    expect(screen.getByText(/"field7": true/)).toBeInTheDocument();
    expect(screen.queryByText(/"field8": true/)).not.toBeInTheDocument();
    expect(
      screen.getByText(t("codePreview.moreLines", { count: 34 }))
    ).toBeInTheDocument();
  });
});
