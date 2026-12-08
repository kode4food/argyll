import React from "react";
import StepEditor from "./StepEditor";
import { t } from "@/app/testUtils/i18n";
import { addTag } from "@/app/testUtils/tags";
import { ArgyllApi, AttributeRole } from "@/app/api";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import type { Space, Step } from "@/app/api";

jest.requireActual("@/app/api");

let stepsInStore: Step[] = [];
let spacesInStore: Space[] = [];
let selectedSpaceId: string | null = null;

jest.mock("@/app/contexts/UIContext", () => ({
  useUI: () => ({ spaceId: selectedSpaceId }),
}));

jest.mock("@/app/store/flowStore", () => ({
  useSteps: () => stepsInStore,
  useSpaces: () => spacesInStore,
  useSpaceSelection: () => ({}),
  useFeeds: () => [],
  useSchemas: () => [],
  useAttributeSchema: () => undefined,
}));

jest.mock("@/app/api", () => ({
  ...jest.requireActual("@/app/api"),
  ArgyllApi: jest.fn(),
  api: {
    listAgentCapabilities: jest.fn().mockResolvedValue({ providers: [] }),
    getExecutionPlan: jest.fn().mockResolvedValue({
      steps: {},
      required: [],
      attributes: {},
      goals: { steps: [] },
    }),
  },
}));

jest.mock("@/app/components/molecules/ScriptEditor", () => ({
  __esModule: true,
  default: ({ value, onChange }: any) => (
    <textarea
      data-testid="script-editor"
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  ),
}));

jest.mock("@/app/components/molecules/DurationInput", () => ({
  __esModule: true,
  default: ({ value, onChange }: any) => (
    <input
      data-testid="duration-input"
      type="text"
      value={value || ""}
      onChange={(e) => {
        // Simulate simple parsing for test
        const val = e.target.value;
        if (!val) {
          onChange(0);
        } else if (/^\d+$/.test(val)) {
          onChange(parseInt(val));
        } else {
          onChange(parseInt(val) || 5000);
        }
      }}
    />
  ),
}));

const MockedArgyllApi = ArgyllApi as jest.MockedClass<typeof ArgyllApi>;

describe("StepEditor", () => {
  const createHttpStep = (): Step => ({
    id: "step-1",
    name: "Test HTTP Step",
    type: "service",
    attributes: {
      input1: { role: AttributeRole.Required },
      input2: { role: AttributeRole.Optional },
      result: { role: AttributeRole.Output },
    },
    http: {
      invoke: { endpoint: "http://localhost:8080/test", timeout: 5000 },
      health: "http://localhost:8080/health",
    },
    predicate: {
      language: "lua",
      source: "return temperature > 100",
    },
  });

  const createScriptStep = (): Step => ({
    id: "step-2",
    name: "Test Script Step",
    type: "script",
    attributes: {
      input1: { role: AttributeRole.Required },
      result: { role: AttributeRole.Output },
    },
    script: {
      language: "lua",
      source: "return {result = 42}",
    },
    predicate: {
      language: "lua",
      source: "return value > 10",
    },
  });

  const editDescription = (value = "Edited") =>
    fireEvent.change(
      screen.getByPlaceholderText(t("stepEditor.descriptionPlaceholder")),
      { target: { value } }
    );

  const mockOnClose = jest.fn();
  const mockOnUpdate = jest.fn();
  const mockUpdateStep = jest.fn();

  beforeEach(() => {
    stepsInStore = [];
    spacesInStore = [];
    selectedSpaceId = null;
    MockedArgyllApi.mockImplementation(
      () =>
        ({
          updateStep: mockUpdateStep,
        }) as Partial<ArgyllApi> as ArgyllApi
    );

    document.body.innerHTML = "";
  });

  afterEach(() => {
    jest.clearAllMocks();
  });

  const createFlowStep = (): Step => ({
    id: "step-flow",
    name: "Test Flow Step",
    type: "flow",
    attributes: {
      input1: { role: AttributeRole.Required },
      output1: { role: AttributeRole.Output },
    },
    flow: {
      goals: { steps: [] },
    },
  });

  const createConstStep = (): Step => ({
    id: "step-const",
    name: "Const Step",
    type: "service",
    attributes: {
      color: {
        role: AttributeRole.Const,
        const: { value: "blue" },
      },
    },
    http: {
      invoke: { endpoint: "http://localhost:8080/test", timeout: 5000 },
    },
  });

  test("renders modal with HTTP step data", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(
        screen.getByText(t("stepEditor.modalEditTitle", { id: "step-1" }))
      ).toBeInTheDocument();
      expect(screen.getByDisplayValue("Test HTTP Step")).toBeInTheDocument();
      expect(
        screen.getByDisplayValue("http://localhost:8080/test")
      ).toBeInTheDocument();
      expect(
        screen.getByDisplayValue("http://localhost:8080/health")
      ).toBeInTheDocument();
      expect(
        screen.getByDisplayValue("return temperature > 100")
      ).toBeInTheDocument();
    });
  });

  test("renders modal with script step data", async () => {
    const step = createScriptStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(
        screen.getByText(t("stepEditor.modalEditTitle", { id: "step-2" }))
      ).toBeInTheDocument();
      expect(screen.getByDisplayValue("Test Script Step")).toBeInTheDocument();
      expect(
        screen.getByDisplayValue("return {result = 42}")
      ).toBeInTheDocument();
      expect(screen.getByDisplayValue("return value > 10")).toBeInTheDocument();
    });
  });

  test("renders required args", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(screen.getByDisplayValue("input1")).toBeInTheDocument();
    });
  });

  test("edits required match", async () => {
    const step = createHttpStep();
    step.attributes.input1.required = {
      match: {
        language: "argyll",
        source: "value.kind",
      },
    };
    mockUpdateStep.mockResolvedValue(undefined);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    const matchInput = await screen.findByDisplayValue("value.kind");
    const [matchLangBtn] = screen.getAllByLabelText(
      t("stepEditor.matchLanguageLabel")
    );
    fireEvent.click(matchLangBtn);
    fireEvent.click(screen.getByRole("option", { name: "Lua" }));
    fireEvent.change(matchInput, {
      target: { value: 'return value.product_type == "email"' },
    });

    fireEvent.click(screen.getByText(t("stepEditor.save")));

    await waitFor(() => {
      expect(mockUpdateStep).toHaveBeenCalledWith(
        "step-1",
        expect.objectContaining({
          attributes: expect.objectContaining({
            input1: expect.objectContaining({
              required: expect.objectContaining({
                match: {
                  language: "lua",
                  source: 'return value.product_type == "email"',
                },
              }),
            }),
          }),
        })
      );
    });
  });

  test("uses match placeholders", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    expect(
      (
        await screen.findAllByPlaceholderText(
          t("stepEditor.matchScriptPlaceholderArgyll")
        )
      )[0]
    ).toBeInTheDocument();

    const [matchLanguageSelect] = screen.getAllByLabelText(
      t("stepEditor.matchLanguageLabel")
    );

    fireEvent.click(matchLanguageSelect);
    fireEvent.click(screen.getByRole("option", { name: "Lua" }));
    await waitFor(() => {
      expect(
        screen.getAllByPlaceholderText(
          t("stepEditor.matchScriptPlaceholderLua")
        )[0]
      ).toBeInTheDocument();
    });
  });

  test("reveals for_each once collect is all or some", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await screen.findByDisplayValue("input2");
    expect(
      screen.queryByLabelText(t("stepEditor.forEachSelect"))
    ).not.toBeInTheDocument();

    const [, optionalCollectSelect] = screen.getAllByLabelText(
      t("stepEditor.collectSelect")
    );
    fireEvent.click(optionalCollectSelect);
    fireEvent.click(screen.getByRole("option", { name: "All" }));

    expect(
      screen.getByLabelText(t("stepEditor.forEachSelect"))
    ).toBeInTheDocument();
  });

  test("renders optional args with deadline", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(screen.getByDisplayValue("input2")).toBeInTheDocument();
      expect(
        screen.getAllByTestId("duration-input").length
      ).toBeGreaterThanOrEqual(1);
    });
  });

  test("renders output args", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(screen.getByDisplayValue("result")).toBeInTheDocument();
    });
  });

  test("renders const default value input", async () => {
    const step = createConstStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(screen.getByDisplayValue("blue")).toBeInTheDocument();
    });
  });

  test("shows placeholder row when no attributes exist", async () => {
    render(
      <StepEditor step={null} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(
        screen.getByText(t("stepEditor.modalCreateTitle"))
      ).toBeInTheDocument();
      expect(
        screen.getByText(
          /Attributes describe how steps share data with each other/i
        )
      ).toBeInTheDocument();
    });
  });

  test("seeds tags from the selected Space", async () => {
    spacesInStore = [
      {
        id: "risk",
        name: "Risk",
        selector: { language: "lua", source: "return true" },
        qbe: [["domain:risk", "tier:gold"]],
      },
    ];
    selectedSpaceId = "risk";

    render(
      <StepEditor step={null} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(screen.getByText("domain:risk")).toBeInTheDocument();
    });
    expect(screen.getByText("tier:gold")).toBeInTheDocument();
  });

  test("seeds no tags without a selected Space", async () => {
    render(
      <StepEditor step={null} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(
        screen.getByText(t("stepEditor.modalCreateTitle"))
      ).toBeInTheDocument();
    });
    expect(
      screen.queryByRole("button", {
        name: `${t("stepEditor.removeTag")} domain:risk`,
      })
    ).not.toBeInTheDocument();
  });

  test("shows every tag a step carries", async () => {
    const step: Step = {
      id: "multi",
      name: "Multi",
      type: "service",
      attributes: {},
      tags: ["domain:risk", "domain:payments", "example"],
    };
    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(screen.getByText("domain:risk")).toBeInTheDocument();
    });
    expect(screen.getByText("domain:payments")).toBeInTheDocument();
    expect(screen.getByText("example")).toBeInTheDocument();
  });

  test("adds a tag and drops it with the chip button", async () => {
    render(
      <StepEditor step={null} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    const input = await screen.findByLabelText(t("stepEditor.tagPlaceholder"));
    await addTag(input, "domain:risk");
    expect(screen.getByText("domain:risk")).toBeInTheDocument();

    fireEvent.click(
      screen.getByRole("button", {
        name: `${t("stepEditor.removeTag")} domain:risk`,
      })
    );
    await waitFor(() =>
      expect(screen.queryByText("domain:risk")).not.toBeInTheDocument()
    );
  });

  test("ignores a duplicate tag", async () => {
    const step = { ...createHttpStep(), tags: ["domain:risk"] };
    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    const input = await screen.findByLabelText(t("stepEditor.tagPlaceholder"));
    await addTag(input, "domain:risk");

    expect(screen.getAllByText("domain:risk")).toHaveLength(1);
  });

  test("updates step name", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const nameInput = screen.getByDisplayValue("Test HTTP Step");
      fireEvent.change(nameInput, { target: { value: "New Name" } });
      expect(screen.getByDisplayValue("New Name")).toBeInTheDocument();
    });
  });

  test("shows and edits the step description", async () => {
    const step = { ...createHttpStep(), description: "does a thing" };

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(screen.getByDisplayValue("does a thing")).toBeInTheDocument();
    });
    fireEvent.change(screen.getByDisplayValue("does a thing"), {
      target: { value: "does another thing" },
    });
    expect(screen.getByDisplayValue("does another thing")).toBeInTheDocument();
  });

  test("renders flow mapping dropdown options", async () => {
    const step = createFlowStep();
    stepsInStore = [
      {
        id: "child-step",
        name: "Child Step",
        type: "service",
        attributes: {},
        http: {
          invoke: { endpoint: "http://localhost:8080/child", timeout: 5000 },
        },
      },
    ];

    const { api } = jest.requireMock("@/app/api");
    const plan = {
      steps: {
        "child-step": {
          id: "child-step",
          name: "Child Step",
          type: "service",
          attributes: {
            in1: { role: AttributeRole.Required },
            out1: { role: AttributeRole.Output },
          },
        },
      },
      required: [],
      attributes: {},
      goals: { steps: ["child-step"] },
    };
    api.getExecutionPlan.mockResolvedValue(plan);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    fireEvent.click(
      await screen.findByRole("button", { name: t("stepEditor.typeFlowLabel") })
    );
    await waitFor(() => {
      const flowButton = screen.getByTitle(t("stepEditor.typeFlowTitle"));
      fireEvent.click(flowButton);
    });

    await waitFor(() => {
      fireEvent.change(screen.getByLabelText(t("goals.addGoal")), {
        target: { value: "child-step" },
      });
    });

    const expandInputMappingButton = await screen.findByRole("button", {
      name: `${t("stepEditor.mappingLabel")} input1`,
    });
    fireEvent.click(expandInputMappingButton);

    fireEvent.click(await screen.findByRole("button", { name: "input1" }));
    expect(
      await screen.findByRole("option", { name: "in1" })
    ).toBeInTheDocument();

    const expandOutputMappingButton = await screen.findByRole("button", {
      name: `${t("stepEditor.mappingLabel")} output1`,
    });
    fireEvent.click(expandOutputMappingButton);

    fireEvent.click(await screen.findByRole("button", { name: "output1" }));
    expect(
      await screen.findByRole("option", { name: "out1" })
    ).toBeInTheDocument();
  });

  test("deduplicates default mappings", async () => {
    const step = createFlowStep();
    stepsInStore = [
      {
        id: "child-step",
        name: "Child Step",
        type: "service",
        attributes: {},
        http: {
          invoke: { endpoint: "http://localhost:8080/child", timeout: 5000 },
        },
      },
    ];

    const { api } = jest.requireMock("@/app/api");
    const plan = {
      steps: {
        "child-step": {
          id: "child-step",
          name: "Child Step",
          type: "service",
          attributes: {
            input1: {
              role: AttributeRole.Required,
            },
            output1: {
              role: AttributeRole.Output,
            },
          },
        },
      },
      required: [],
      attributes: {},
      goals: { steps: ["child-step"] },
    };
    api.getExecutionPlan.mockResolvedValue(plan);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    fireEvent.click(
      await screen.findByRole("button", { name: t("stepEditor.typeFlowLabel") })
    );
    await waitFor(() => {
      const flowButton = screen.getByTitle(t("stepEditor.typeFlowTitle"));
      fireEvent.click(flowButton);
    });

    await waitFor(() => {
      fireEvent.change(screen.getByLabelText(t("goals.addGoal")), {
        target: { value: "child-step" },
      });
    });

    const expandInputMappingButton = await screen.findByRole("button", {
      name: `${t("stepEditor.mappingLabel")} input1`,
    });
    fireEvent.click(expandInputMappingButton);

    fireEvent.click(screen.getByRole("button", { name: "input1" }));
    expect(screen.getAllByRole("option", { name: "input1" })).toHaveLength(1);

    const expandOutputMappingButton = await screen.findByRole("button", {
      name: `${t("stepEditor.mappingLabel")} output1`,
    });
    fireEvent.click(expandOutputMappingButton);

    fireEvent.click(screen.getByRole("button", { name: "output1" }));
    expect(screen.getAllByRole("option", { name: "output1" })).toHaveLength(1);
  });

  test("updates predicate", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const predicateInput = screen.getByDisplayValue(
        "return temperature > 100"
      );
      fireEvent.change(predicateInput, {
        target: { value: "(< temperature 50)" },
      });
      expect(
        screen.getByDisplayValue("(< temperature 50)")
      ).toBeInTheDocument();
    });
  });

  test("adds attribute via add button", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const addButton = screen.getByTitle(t("stepEditor.addAttribute"));
      fireEvent.click(addButton);
    });

    await waitFor(() => {
      const inputs = screen.getAllByPlaceholderText("name");
      expect(inputs.length).toBe(4);
    });
  });

  test("removes attribute via remove button", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const removeButtons = screen.getAllByTitle("Remove Attribute");
      const initialCount = removeButtons.length;
      fireEvent.click(removeButtons[0]);

      waitFor(() => {
        const updatedButtons = screen.getAllByTitle("Remove Attribute");
        expect(updatedButtons.length).toBe(initialCount - 1);
      });
    });
  });

  test("saves updated step successfully", async () => {
    const step = createHttpStep();
    mockUpdateStep.mockResolvedValue(undefined);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );
    editDescription();

    await waitFor(() => {
      const saveButton = screen.getByText(t("stepEditor.save"));
      fireEvent.click(saveButton);
    });

    await waitFor(() => {
      expect(mockUpdateStep).toHaveBeenCalledWith(
        "step-1",
        expect.objectContaining({
          name: "Test HTTP Step",
          type: "service",
          http: expect.objectContaining({
            invoke: expect.objectContaining({
              endpoint: "http://localhost:8080/test",
              timeout: 5000,
            }),
            health: "http://localhost:8080/health",
          }),
          predicate: expect.objectContaining({
            language: "lua",
            source: "return temperature > 100",
          }),
        })
      );
      expect(mockOnUpdate).toHaveBeenCalled();
      expect(mockOnClose).toHaveBeenCalled();
    });
  });

  test("saves attribute mapping edits", async () => {
    const step = createHttpStep();
    mockUpdateStep.mockResolvedValue(undefined);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    const expandMappingButton = await screen.findByRole("button", {
      name: `${t("stepEditor.mappingLabel")} input1`,
    });
    fireEvent.click(expandMappingButton);

    const sourceInput = await screen.findByPlaceholderText("input1");
    fireEvent.change(sourceInput, {
      target: { value: "request_payload" },
    });

    const scriptInput = await screen.findByPlaceholderText(
      t("stepEditor.mappingScriptPlaceholderArgyll")
    );
    fireEvent.change(scriptInput, {
      target: { value: "request_payload.payload.input" },
    });

    const saveButton = screen.getByText(t("stepEditor.save"));
    fireEvent.click(saveButton);

    await waitFor(() => {
      expect(mockUpdateStep).toHaveBeenCalledWith(
        "step-1",
        expect.objectContaining({
          attributes: expect.objectContaining({
            input1: expect.objectContaining({
              required: {
                mapping: {
                  name: "request_payload",
                  selector: {
                    language: "argyll",
                    source: "request_payload.payload.input",
                  },
                },
              },
            }),
          }),
        })
      );
    });
  });

  test("uses mapping placeholders", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    const expandMappingButton = await screen.findByRole("button", {
      name: `${t("stepEditor.mappingLabel")} input1`,
    });
    fireEvent.click(expandMappingButton);

    expect(
      await screen.findByPlaceholderText(
        t("stepEditor.mappingScriptPlaceholderArgyll")
      )
    ).toBeInTheDocument();

    const mappingLanguageSelect = screen.getByLabelText(
      t("stepEditor.mappingLanguageLabel")
    );

    fireEvent.click(mappingLanguageSelect);
    fireEvent.click(screen.getByRole("option", { name: "Lua" }));
    await waitFor(() => {
      expect(
        screen.getByPlaceholderText(t("stepEditor.mappingScriptPlaceholderLua"))
      ).toBeInTheDocument();
    });

    fireEvent.click(mappingLanguageSelect);
    fireEvent.click(screen.getByRole("option", { name: "Argyll" }));
    await waitFor(() => {
      expect(
        screen.getByPlaceholderText(
          t("stepEditor.mappingScriptPlaceholderArgyll")
        )
      ).toBeInTheDocument();
    });
  });

  test("returns to Basic with an incomplete Agent draft and validates on save", async () => {
    const step: Step = {
      id: "agent-draft",
      name: "Agent draft",
      type: "agent",
      agent: {
        provider: "",
        model: "",
        prologue: "Draft",
        max_turns: 4,
        max_tokens: 1024,
      },
    };
    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    fireEvent.click(
      await screen.findByRole("button", { name: t("stepEditor.modeJson") })
    );
    fireEvent.change(screen.getByTestId("script-editor"), {
      target: {
        value: JSON.stringify({
          ...step,
          agent: { prologue: "Edited in JSON" },
        }),
      },
    });
    fireEvent.click(
      screen.getByRole("button", { name: t("stepEditor.modeBasic") })
    );

    expect(
      await screen.findByRole("region", {
        name: t("stepEditor.agentConfigLabel"),
      })
    ).toBeInTheDocument();
    expect(screen.getByDisplayValue("Edited in JSON")).toBeInTheDocument();
    expect(
      screen.queryByText(t("stepEditor.agentProviderRequired"))
    ).toBeNull();
    fireEvent.click(screen.getByText(t("stepEditor.save")));
    expect(
      screen.getByText(t("stepEditor.agentProviderRequired"))
    ).toBeInTheDocument();
    expect(mockUpdateStep).not.toHaveBeenCalled();
  });

  test("keeps malformed Agent configuration in JSON mode", async () => {
    render(
      <StepEditor
        step={createHttpStep()}
        onClose={mockOnClose}
        onUpdate={mockOnUpdate}
      />
    );
    fireEvent.click(
      await screen.findByRole("button", { name: t("stepEditor.modeJson") })
    );
    const draft = JSON.stringify({ type: "agent", agent: { mcp: "tools" } });
    fireEvent.change(screen.getByTestId("script-editor"), {
      target: { value: draft },
    });
    fireEvent.click(
      screen.getByRole("button", { name: t("stepEditor.modeBasic") })
    );
    expect(
      screen.getByText(t("stepEditor.invalidJsonAgent"))
    ).toBeInTheDocument();
    expect(screen.getByTestId("script-editor")).toHaveValue(draft);
  });

  test("saves JSON edits that remove an invoke timeout", async () => {
    const step = createHttpStep();
    mockUpdateStep.mockResolvedValue(undefined);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    const jsonModeButton = await screen.findByRole("button", {
      name: t("stepEditor.modeJson"),
    });
    fireEvent.click(jsonModeButton);

    const jsonInput = await screen.findByTestId("script-editor");

    delete step.http?.invoke.timeout;
    fireEvent.change(jsonInput, {
      target: {
        value: JSON.stringify(
          {
            ...step,
            name: "Updated via JSON",
          },
          null,
          2
        ),
      },
    });

    fireEvent.click(screen.getByText(t("stepEditor.save")));

    await waitFor(() => {
      expect(mockUpdateStep).toHaveBeenCalledWith(
        "step-1",
        expect.objectContaining({
          name: "Updated via JSON",
        })
      );
    });
    expect(mockUpdateStep.mock.calls[0][1].http.invoke).not.toHaveProperty(
      "timeout"
    );
  });

  test("shows error when endpoint is empty", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const endpointInput = screen.getByDisplayValue(
        "http://localhost:8080/test"
      );
      fireEvent.change(endpointInput, { target: { value: "" } });

      const saveButton = screen.getByText(t("stepEditor.save"));
      fireEvent.click(saveButton);
    });

    await waitFor(() => {
      expect(
        screen.getByText(t("stepEditor.endpointRequired"))
      ).toBeInTheDocument();
      expect(mockUpdateStep).not.toHaveBeenCalled();
    });
  });

  test("keeps an omitted invoke timeout unset when saving", async () => {
    const step = createHttpStep();
    delete step.http?.invoke.timeout;
    mockUpdateStep.mockResolvedValue(step);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    expect(screen.getAllByTestId("duration-input").at(-1)).toHaveValue("");
    editDescription();
    fireEvent.click(screen.getByText(t("stepEditor.save")));

    await waitFor(() => {
      expect(mockUpdateStep).toHaveBeenCalledTimes(1);
    });
    expect(mockUpdateStep.mock.calls[0][1].http.invoke).not.toHaveProperty(
      "timeout"
    );
  });

  test.each(["", "0"])(
    "clears an explicit invoke timeout with %j",
    async (value) => {
      const step = createHttpStep();
      mockUpdateStep.mockResolvedValue(step);

      render(
        <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
      );

      const durationInputs = screen.getAllByTestId("duration-input");
      fireEvent.change(durationInputs[durationInputs.length - 1], {
        target: { value },
      });
      fireEvent.click(screen.getByText(t("stepEditor.save")));

      await waitFor(() => {
        expect(mockUpdateStep).toHaveBeenCalledTimes(1);
      });
      expect(mockUpdateStep.mock.calls[0][1].http.invoke).not.toHaveProperty(
        "timeout"
      );
    }
  );

  test("handles API error on save", async () => {
    const step = createHttpStep();
    mockUpdateStep.mockRejectedValue(new Error("Server error"));

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );
    editDescription();

    await waitFor(() => {
      const saveButton = screen.getByText(t("stepEditor.save"));
      fireEvent.click(saveButton);
    });

    await waitFor(() => {
      expect(screen.getByText("Server error")).toBeInTheDocument();
      expect(mockOnUpdate).not.toHaveBeenCalled();
      expect(mockOnClose).not.toHaveBeenCalled();
    });
  });

  test("handles generic error on save", async () => {
    const step = createHttpStep();
    mockUpdateStep.mockRejectedValue(new Error("Network error"));

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );
    editDescription();

    await waitFor(() => {
      const saveButton = screen.getByText(t("stepEditor.save"));
      fireEvent.click(saveButton);
    });

    await waitFor(() => {
      expect(screen.getByText("Network error")).toBeInTheDocument();
    });
  });

  test("closes modal on cancel", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );
    editDescription();

    await waitFor(() => {
      const cancelButton = screen.getByText(t("stepEditor.cancel"));
      fireEvent.click(cancelButton);
      expect(mockOnClose).toHaveBeenCalled();
    });
  });

  test("offers Close and no Save until the Step changes", () => {
    render(
      <StepEditor
        step={createHttpStep()}
        onClose={mockOnClose}
        onUpdate={mockOnUpdate}
      />
    );
    const save = screen.getByText(t("stepEditor.save"));
    expect(screen.getByText(t("stepEditor.close"))).toBeInTheDocument();
    expect(save).toBeDisabled();

    editDescription();
    expect(screen.getByText(t("stepEditor.cancel"))).toBeInTheDocument();
    expect(save).toBeEnabled();

    editDescription("");
    expect(screen.getByText(t("stepEditor.close"))).toBeInTheDocument();
    expect(save).toBeDisabled();
  });

  test("offers Cancel and Create for an unsaved draft", () => {
    render(
      <StepEditor
        step={null}
        draft={createScriptStep()}
        onClose={mockOnClose}
        onUpdate={mockOnUpdate}
      />
    );
    expect(screen.getByText(t("stepEditor.cancel"))).toBeInTheDocument();
    expect(screen.getByText(t("stepEditor.create"))).toBeEnabled();
  });

  test("closes modal on backdrop click", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const dialog = document.querySelector("dialog");
      fireEvent.click(dialog!);
      expect(mockOnClose).toHaveBeenCalled();
    });
  });

  test("does not close modal on content click", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const body = document.querySelector("dialog > div:nth-child(2)");
      fireEvent.click(body!);
      expect(mockOnClose).not.toHaveBeenCalled();
    });
  });

  test("closes modal when the dialog closes", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const dialog = document.querySelector("dialog");
      fireEvent(dialog!, new Event("close"));
      expect(mockOnClose).toHaveBeenCalled();
    });
  });

  test("disables buttons while saving", async () => {
    const step = createHttpStep();
    mockUpdateStep.mockImplementation(
      () => new Promise((resolve) => setTimeout(resolve, 100))
    );

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );
    editDescription();

    await waitFor(() => {
      const saveButton = screen.getByText(t("stepEditor.save"));
      fireEvent.click(saveButton);
    });

    await waitFor(() => {
      expect(screen.getByText(t("stepEditor.saving"))).toBeInTheDocument();
      const cancelButton = screen.getByText(t("stepEditor.cancel"));
      expect(cancelButton).toBeDisabled();
    });
  });

  test("handles empty predicate", async () => {
    const step = createHttpStep();
    mockUpdateStep.mockResolvedValue(undefined);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const predicateInput = screen.getByDisplayValue(
        "return temperature > 100"
      );
      fireEvent.change(predicateInput, { target: { value: "" } });

      const saveButton = screen.getByText(t("stepEditor.save"));
      fireEvent.click(saveButton);
    });

    await waitFor(() => {
      expect(mockUpdateStep).toHaveBeenCalledWith(
        "step-1",
        expect.objectContaining({
          predicate: undefined,
        })
      );
    });
  });

  test("handles empty health check", async () => {
    const step = createHttpStep();
    mockUpdateStep.mockResolvedValue(undefined);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const healthInput = screen.getByDisplayValue(
        "http://localhost:8080/health"
      );
      fireEvent.change(healthInput, { target: { value: "" } });

      const saveButton = screen.getByText(t("stepEditor.save"));
      fireEvent.click(saveButton);
    });

    await waitFor(() => {
      expect(mockUpdateStep).toHaveBeenCalledWith(
        "step-1",
        expect.objectContaining({
          http: expect.objectContaining({
            invoke: expect.objectContaining({
              endpoint: "http://localhost:8080/test",
              timeout: expect.any(Number),
            }),
            health: undefined,
          }),
        })
      );
    });
  });

  test("updates optional arg deadline", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(screen.getByDisplayValue("input2")).toBeInTheDocument();
    });

    expect(
      screen.getAllByTestId("duration-input").length
    ).toBeGreaterThanOrEqual(1);
  });

  test("opens the dialog", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      expect(document.querySelector("dialog")).toHaveAttribute("open");
    });
  });

  test("uses diagram container sizing", async () => {
    const step = createHttpStep();
    const div = document.createElement("div");
    Object.defineProperty(div, "getBoundingClientRect", {
      value: () => ({ width: 1000, height: 800 }),
    });
    const containerRef = {
      current: div,
    } as React.RefObject<HTMLDivElement>;

    render(
      <StepEditor
        step={step}
        onClose={mockOnClose}
        onUpdate={mockOnUpdate}
        diagramContainerRef={containerRef}
      />
    );

    await waitFor(() => {
      const dialog = document.querySelector("dialog") as HTMLElement;
      expect(dialog).toHaveStyle({ width: "800px", height: "691.2px" });
    });
  });

  test("updates script code", async () => {
    const step = createScriptStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const scriptEditors = screen.getAllByTestId("script-editor");
      const scriptCodeEditor = scriptEditors.find(
        (e) => (e as HTMLTextAreaElement).value === "return {result = 42}"
      ) as HTMLTextAreaElement;
      fireEvent.change(scriptCodeEditor, {
        target: { value: "return {result = 100}" },
      });
      expect(
        screen.getByDisplayValue("return {result = 100}")
      ).toBeInTheDocument();
    });
  });

  test("saves script step successfully", async () => {
    const step = createScriptStep();
    mockUpdateStep.mockResolvedValue(undefined);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );
    editDescription();

    await waitFor(() => {
      const saveButton = screen.getByText(t("stepEditor.save"));
      fireEvent.click(saveButton);
    });

    await waitFor(() => {
      expect(mockUpdateStep).toHaveBeenCalledWith(
        "step-2",
        expect.objectContaining({
          type: "script",
          script: {
            language: "lua",
            source: "return {result = 42}",
          },
        })
      );
      expect(mockOnUpdate).toHaveBeenCalled();
      expect(mockOnClose).toHaveBeenCalled();
    });
  });

  test("shows error when script code is empty", async () => {
    const step = createScriptStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    await waitFor(() => {
      const scriptEditors = screen.getAllByTestId("script-editor");
      const scriptCodeEditor = scriptEditors.find(
        (e) => (e as HTMLTextAreaElement).value === "return {result = 42}"
      ) as HTMLTextAreaElement;
      fireEvent.change(scriptCodeEditor, { target: { value: "" } });

      const saveButton = screen.getByText(t("stepEditor.save"));
      fireEvent.click(saveButton);
    });

    await waitFor(() => {
      expect(
        screen.getByText(t("stepEditor.scriptRequired"))
      ).toBeInTheDocument();
      expect(mockUpdateStep).not.toHaveBeenCalled();
    });
  });

  test("switches from HTTP to script type", async () => {
    const step = createHttpStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    fireEvent.click(
      await screen.findByRole("button", {
        name: t("stepEditor.typeServiceLabel"),
      })
    );
    await waitFor(() => {
      const scriptButton = screen.getByTitle(t("stepEditor.typeScriptTitle"));
      fireEvent.click(scriptButton);
    });

    await waitFor(() => {
      expect(screen.getByText(t("stepEditor.scriptLabel"))).toBeInTheDocument();
      expect(
        screen.queryByPlaceholderText("http://localhost:8080/process")
      ).not.toBeInTheDocument();
    });
  });

  test("switches from script to HTTP type", async () => {
    const step = createScriptStep();

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );

    fireEvent.click(
      await screen.findByRole("button", {
        name: t("stepEditor.typeScriptLabel"),
      })
    );
    await waitFor(() => {
      const syncButton = screen.getByTitle(t("stepEditor.typeServiceTitle"));
      fireEvent.click(syncButton);
    });

    await waitFor(() => {
      expect(
        screen.getByPlaceholderText("http://localhost:8080/process")
      ).toBeInTheDocument();
      expect(
        screen.queryByText(t("stepEditor.scriptLabel"))
      ).not.toBeInTheDocument();
    });
  });

  test("clears script from HTTP steps", async () => {
    const step = createHttpStep();
    mockUpdateStep.mockResolvedValue(undefined);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );
    editDescription();

    await waitFor(() => {
      const saveButton = screen.getByText(t("stepEditor.save"));
      fireEvent.click(saveButton);
    });

    await waitFor(() => {
      expect(mockUpdateStep).toHaveBeenCalledWith(
        "step-1",
        expect.objectContaining({
          script: undefined,
        })
      );
    });
  });

  test("clears HTTP from script steps", async () => {
    const step = createScriptStep();
    mockUpdateStep.mockResolvedValue(undefined);

    render(
      <StepEditor step={step} onClose={mockOnClose} onUpdate={mockOnUpdate} />
    );
    editDescription();

    await waitFor(() => {
      const saveButton = screen.getByText(t("stepEditor.save"));
      fireEvent.click(saveButton);
    });

    await waitFor(() => {
      expect(mockUpdateStep).toHaveBeenCalledWith(
        "step-2",
        expect.objectContaining({
          http: undefined,
        })
      );
    });
  });
});
