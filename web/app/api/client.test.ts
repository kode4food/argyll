import { useAuthStore } from "@/app/store/authStore";
import { ArgyllApi, ProblemError } from "./client";
import { AttributeRole, Feed, Space, Step } from "./types";

const fetchMock = jest.fn() as jest.MockedFunction<typeof fetch>;
global.fetch = fetchMock;

const respond = (data: unknown, init: Partial<Response> = {}) => {
  fetchMock.mockResolvedValueOnce({
    ok: true,
    status: 200,
    statusText: "OK",
    json: jest.fn().mockResolvedValue(data),
    ...init,
  } as Response);
};

const step: Step = {
  id: "step-1",
  name: "Test Step",
  type: "service",
  attributes: {},
  http: { endpoint: "http://localhost:8080/test", timeout: 5000 },
};

const space: Space = {
  id: "risk",
  name: "Risk",
  selector: {
    language: "argyll",
    source: '"domain:risk" in value.tags',
  },
};

const feed: Feed = {
  id: "total",
  name: "Total",
  value: "0",
  fold: { language: "lua", source: "return feed + amount" },
  attributes: ["amount"],
};

describe("ArgyllApi", () => {
  const api = new ArgyllApi("http://localhost:8080");

  beforeEach(() => {
    fetchMock.mockReset();
  });

  test.each([
    ["registers", () => api.registerStep(step), "POST", "/engine/steps"],
    [
      "updates",
      () => api.updateStep(step.id, step),
      "PUT",
      `/engine/steps/${step.id}`,
    ],
  ])("%s a step", async (_, request, method, path) => {
    respond({ step });

    await expect(request()).resolves.toEqual(step);
    expect(fetchMock).toHaveBeenCalledWith(
      `http://localhost:8080${path}`,
      expect.objectContaining({ method, body: JSON.stringify(step) })
    );
  });

  test("starts a flow", async () => {
    const response = { flow_id: "wf-1" };
    respond(response);

    await expect(
      api.startFlow({
        id: "wf-1",
        goalSteps: [["step-1"], ["step-2"]],
        initialState: { input: ["value"] },
      })
    ).resolves.toEqual(response);
    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/engine/flows",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({
          id: "wf-1",
          goals: { steps: ["step-1"], else: { steps: ["step-2"] } },
          init: { input: ["value"] },
        }),
      })
    );
  });

  test.each([
    ["registers", () => api.registerFeed(feed), "POST", "/engine/feeds"],
    [
      "updates",
      () => api.updateFeed(feed.id, feed),
      "PUT",
      `/engine/feeds/${feed.id}`,
    ],
  ])("%s a Feed", async (_, request, method, path) => {
    respond({ feed, message: "ok" });

    await expect(request()).resolves.toEqual(feed);
    expect(fetchMock).toHaveBeenCalledWith(
      `http://localhost:8080${path}`,
      expect.objectContaining({ method, body: JSON.stringify(feed) })
    );
  });

  test("gets a Feed", async () => {
    const response = {
      feed,
      state: { id: feed.id, version: "v1", value: 3, last_updated: "" },
    };
    respond(response);

    await expect(api.getFeed(feed.id)).resolves.toEqual(response);
    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/engine/feeds/total",
      expect.anything()
    );
  });

  test("checks access with an authenticated read", async () => {
    respond({});

    await expect(api.checkAccess()).resolves.toBeUndefined();
    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/engine/health",
      expect.anything()
    );
  });

  test("lists Agent capabilities", async () => {
    const providers = [
      {
        provider: "openai",
        models: [{ id: "model" }],
        mcp: [{ server: "crm" }],
      },
    ];
    respond({ providers });

    await expect(api.listAgentCapabilities()).resolves.toEqual({ providers });
    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/engine/agents/capabilities",
      expect.anything()
    );
  });

  test("unregisters a Feed", async () => {
    respond({ message: "ok" });

    await api.unregisterFeed(feed.id);
    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/engine/feeds/total",
      expect.objectContaining({ method: "DELETE" })
    );
  });

  test("previews a Space", async () => {
    const preview = { space, step_ids: ["step-1"] };
    respond(preview);

    await expect(api.previewSpace(space)).resolves.toEqual(preview);
    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/engine/spaces/preview",
      expect.objectContaining({ method: "POST", body: JSON.stringify(space) })
    );
  });

  test("normalizes null preview Step IDs", async () => {
    respond({ space, step_ids: null });

    await expect(api.previewSpace(space)).resolves.toEqual({
      space,
      step_ids: [],
    });
  });

  test("queries recent flows", async () => {
    respond({ flows: [] });

    await expect(api.listFlowsPage()).resolves.toEqual({ flows: [] });
    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/engine/flows/query",
      expect.objectContaining({
        body: JSON.stringify({}),
      })
    );
  });

  test("fetches an execution plan with the caller signal", async () => {
    const plan = {
      goals: { steps: ["step-2"] },
      required: ["input1"],
      steps: {
        "step-1": {
          step: {
            ...step,
            attributes: {
              input1: {
                role: AttributeRole.Output,
              },
            },
          },
        },
      },
      attributes: {},
    };
    const controller = new AbortController();
    respond(plan);

    await expect(
      api.getExecutionPlan({
        goalSteps: [["step-2"]],
        initialState: { input: ["value"] },
        spaceId: "payments",
        signal: controller.signal,
      })
    ).resolves.toEqual(plan);
    const init = fetchMock.mock.calls[0][1] as RequestInit;
    expect(init.body).toBe(
      JSON.stringify({
        goals: { steps: ["step-2"] },
        init: { input: ["value"] },
        space_id: "payments",
      })
    );
    expect(init.signal).toBeInstanceOf(AbortSignal);
  });

  test("throws the problem with its field errors", async () => {
    const problem = {
      type: "urn:argyll:problem:invalid-request",
      title: "Invalid request",
      status: 400,
      detail: "invalid step: schema rejects value",
      errors: [
        {
          detail: "maximum: got 2, want 1",
          pointer: "/attributes/p/const/value",
        },
      ],
    };
    respond(problem, { ok: false, status: 400, statusText: "Bad Request" });

    const err = await api
      .getExecutionPlan({ goalSteps: [["step-1"]] })
      .catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ProblemError);
    expect((err as ProblemError).message).toBe(problem.detail);
    expect((err as ProblemError).problem).toEqual(problem);
  });

  test("throws the problem title without a detail", async () => {
    respond(
      { title: "Not found", status: 404 },
      { ok: false, status: 404, statusText: "Not Found" }
    );

    await expect(api.listAgentCapabilities()).rejects.toThrow("Not found");
  });

  test("throws the status without a problem body", async () => {
    respond(null, {
      ok: false,
      status: 502,
      statusText: "Bad Gateway",
    });

    await expect(api.listAgentCapabilities()).rejects.toThrow(
      "502 Bad Gateway"
    );
  });

  test("sends the sign-in token", async () => {
    useAuthStore.setState({ token: "jwt" });
    respond({ providers: [] });

    await api.listAgentCapabilities();
    useAuthStore.setState({ token: null });

    const init = fetchMock.mock.calls[0][1] as RequestInit;
    expect(init.headers).toMatchObject({ Authorization: "Bearer jwt" });
  });

  test("signs in again when the token is rejected", async () => {
    const login = jest.fn().mockResolvedValue(undefined);
    useAuthStore.setState({ isEnabled: true, login });
    respond(
      { detail: "authentication required" },
      { ok: false, status: 401, statusText: "Unauthorized" }
    );

    await expect(api.listAgentCapabilities()).rejects.toThrow(
      "authentication required"
    );
    useAuthStore.setState({ isEnabled: false });
    expect(login).toHaveBeenCalled();
  });

  test("throws the problem detail", async () => {
    respond(
      { status: 401, detail: "API key missing" },
      { ok: false, status: 401, statusText: "Unauthorized" }
    );

    await expect(api.listAgentCapabilities()).rejects.toThrow(
      "API key missing"
    );
  });

  test("chats with an Agent", async () => {
    const request = {
      provider: "anthropic",
      model: "claude",
      messages: [{ role: "user" as const, content: "hi" }],
    };
    const reply = { reply: "hello", usage: { input_tokens: 3 } };
    respond(reply);

    await expect(api.chatWithAgent(request)).resolves.toEqual(reply);
    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/chat",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify(request),
      })
    );
  });
});
