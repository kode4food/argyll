import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AttributeRole, Schema, Step } from "@/app/api";
import { useFlowStore } from "@/app/store/flowStore";
import { t } from "@/app/testUtils/i18n";
import SchemaManager from "./SchemaManager";

jest.mock("@/app/components/molecules/ScriptEditor", () => ({
  __esModule: true,
  default: ({ value, onChange, language }: any) => (
    <textarea
      data-testid="schema-editor"
      data-language={language}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  ),
}));

jest.mock("@/app/api", () => ({
  ...jest.requireActual("@/app/api"),
  api: {
    registerSchema: jest.fn(),
    updateSchema: jest.fn(),
    unregisterSchema: jest.fn(),
  },
}));

import { api } from "@/app/api";

const mockApi = api as jest.Mocked<typeof api>;

const ORDER: Schema = {
  name: "urn:acme:billing/order",
  schema: { description: "An order", type: "object" },
};

const STEPS: Step[] = [
  {
    id: "charge",
    name: "Charge",
    type: "service",
    attributes: {
      "urn:acme:billing/order": { role: AttributeRole.Required },
      amount: { role: AttributeRole.Output },
    },
  },
  {
    id: "place",
    name: "Place",
    type: "service",
    attributes: {
      "urn:acme:billing/order": { role: AttributeRole.Output },
    },
  },
  // A Step without Attributes arrives with null in their place
  {
    id: "ping",
    name: "Ping",
    type: "service",
    attributes: null as unknown as Step["attributes"],
  },
];

const button = (key: string) => screen.getByRole("button", { name: t(key) });

const editor = () => screen.getByTestId("schema-editor");

describe("SchemaManager", () => {
  beforeEach(() => {
    jest.resetAllMocks();
    useFlowStore.setState({ schemas: [ORDER], steps: STEPS });
    mockApi.registerSchema.mockImplementation(async (schema) => schema);
    mockApi.updateSchema.mockImplementation(async (schema) => schema);
    mockApi.unregisterSchema.mockResolvedValue();
  });

  const open = (onClose = jest.fn()) =>
    render(<SchemaManager isOpen onClose={onClose} />);

  test("lists schemas with descriptions and declaring Steps", () => {
    open();
    expect(screen.getByText(ORDER.name)).toBeInTheDocument();
    expect(screen.getByText("(An order)")).toBeInTheDocument();
    expect(screen.getByText("Place")).toHaveClass("tag");
    expect(screen.getByText("Charge")).toHaveClass("tag");
    expect(screen.getByText("Place").closest(".stepGroup")).toHaveTextContent(
      t("schemaManager.producersLabel")
    );
    expect(screen.getByText("Charge").closest(".stepGroup")).toHaveTextContent(
      t("schemaManager.consumersLabel")
    );
  });

  test("lists only the Step groups a schema has", () => {
    useFlowStore.setState({ steps: [STEPS[0]] });
    open();
    expect(screen.getByText("Charge")).toBeInTheDocument();
    expect(
      screen.queryByText(t("schemaManager.producersLabel"), { exact: false })
    ).not.toBeInTheDocument();
  });

  test("shows empty state", () => {
    useFlowStore.setState({ schemas: [] });
    open();
    expect(screen.getByText(t("schemaManager.empty"))).toBeInTheDocument();
  });

  test("views a schema with the Steps that produce and consume it", () => {
    open();
    fireEvent.click(screen.getByText(ORDER.name));

    expect(
      screen.getByText(t("schemaManager.updateTitle"))
    ).toBeInTheDocument();
    expect(screen.getByLabelText(t("schemaManager.nameLabel"))).toBeDisabled();
    expect(editor()).toHaveAttribute("data-language", "json");
    expect(JSON.parse((editor() as HTMLTextAreaElement).value)).toEqual(
      ORDER.schema
    );
    expect(
      screen.getByText(t("schemaManager.producersLabel")).parentElement
    ).toHaveTextContent("Place");
    expect(
      screen.getByText(t("schemaManager.consumersLabel")).parentElement
    ).toHaveTextContent("Charge");
    expect(button("schemaManager.save")).toBeDisabled();
  });

  test("marks Step groups without registered Steps", () => {
    useFlowStore.setState({ steps: [] });
    open();
    fireEvent.click(screen.getByText(ORDER.name));

    expect(screen.getAllByText(t("schemaManager.stepsNone"))).toHaveLength(2);
  });

  test("creates a schema", async () => {
    open();
    fireEvent.click(button("schemaManager.new"));
    expect(button("schemaManager.save")).toBeDisabled();

    fireEvent.change(screen.getByLabelText(t("schemaManager.nameLabel")), {
      target: { value: "amount" },
    });
    fireEvent.change(editor(), { target: { value: '{"type":"number"}' } });
    fireEvent.click(button("schemaManager.save"));

    await waitFor(() =>
      expect(mockApi.registerSchema).toHaveBeenCalledWith({
        name: "amount",
        schema: { type: "number" },
      })
    );
    await waitFor(() =>
      expect(button("schemaManager.new")).toBeInTheDocument()
    );
  });

  test("holds Save while the schema is invalid", () => {
    open();
    fireEvent.click(screen.getByText(ORDER.name));
    fireEvent.change(editor(), { target: { value: "[1, 2]" } });

    expect(
      screen.getByText(t("schemaManager.schemaInvalid"))
    ).toBeInTheDocument();
    expect(button("schemaManager.save")).toBeDisabled();
  });

  test("updates a schema", async () => {
    open();
    fireEvent.click(screen.getByText(ORDER.name));
    fireEvent.change(editor(), {
      target: { value: '{"type":"object","required":["id"]}' },
    });
    fireEvent.click(button("schemaManager.save"));

    await waitFor(() =>
      expect(mockApi.updateSchema).toHaveBeenCalledWith({
        name: ORDER.name,
        schema: { type: "object", required: ["id"] },
      })
    );
  });

  test("deletes a schema", async () => {
    open();
    fireEvent.click(screen.getByText(ORDER.name));
    fireEvent.click(button("schemaManager.delete"));

    await waitFor(() =>
      expect(mockApi.unregisterSchema).toHaveBeenCalledWith(ORDER.name)
    );
  });

  test("shows a failed save", async () => {
    mockApi.updateSchema.mockRejectedValue(new Error("rejected"));
    open();
    fireEvent.click(screen.getByText(ORDER.name));
    fireEvent.change(editor(), { target: { value: '{"type":"string"}' } });
    fireEvent.click(button("schemaManager.save"));

    expect(await screen.findByText("rejected")).toBeInTheDocument();
  });

  test("closes", () => {
    const onClose = jest.fn();
    open(onClose);
    fireEvent.click(button("schemaManager.close"));
    expect(onClose).toHaveBeenCalled();
  });
});
