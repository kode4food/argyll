import { render } from "@testing-library/react";
import WebSocketProvider from "./WebSocketProvider";
import { useWebSocketClient } from "@/app/hooks/useWebSocketClient";

const useWebSocketClientMock = useWebSocketClient as jest.MockedFunction<
  typeof useWebSocketClient
>;

jest.mock("@/app/store/flowStore", () => ({
  useFlowStore: Object.assign(
    (selector: (state: any) => unknown) => {
      const state = (globalThis as any).__websocketStoreState;
      return selector(state);
    },
    {
      getState: () => (globalThis as any).__websocketStoreState,
    }
  ),
  __storeState: {
    selectedFlow: "flow-1",
    flowData: {
      id: "flow-1",
      status: "active",
      state: {},
      started_at: "2024-01-01T00:00:00Z",
    },
    flows: [
      {
        id: "flow-1",
        status: "active",
        timestamp: "2024-01-01T00:00:00Z",
      },
    ],
    visibleFlowIDs: [],
    loadSteps: jest.fn(),
    addFlow: jest.fn(),
    addStep: jest.fn(),
    updateStep: jest.fn(),
    removeStep: jest.fn(),
    updateStepHealth: jest.fn(),
    setHealthState: jest.fn(),
    setCatalogState: jest.fn(),
    setStepSpaces: jest.fn(),
    setSpace: jest.fn(),
    removeSpace: jest.fn(),
    setFeed: jest.fn(),
    removeFeed: jest.fn(),
    setSchema: jest.fn(),
    removeSchema: jest.fn(),
    setWatchedFeeds: jest.fn(),
    setWatchedFeed: jest.fn(),
    watchedFeeds: {},
    initializeExecutions: jest.fn(),
    updateExecution: jest.fn(),
    updateWorkItem: jest.fn(),
    updateFlowData: jest.fn(),
    setFlowNotFound: jest.fn(),
    setEngineSocketStatus: jest.fn(),
    engineReconnectRequest: 0,
  },
}));

jest.mock("@/app/hooks/useWebSocketClient");

function makeClient(overrides?: Record<string, any>) {
  const subscribe = jest.fn((_subscription, _handler) => {
    return String(subscribe.mock.calls.length);
  });

  return {
    connectionStatus: "connected",
    reconnectAttempt: 0,
    subscribe,
    unsubscribe: jest.fn(),
    reconnect: jest.fn(),
    ...overrides,
  };
}

describe("WebSocketProvider", () => {
  beforeEach(() => {
    jest.clearAllMocks();
    const flowStore = require("@/app/store/flowStore");
    (globalThis as any).__websocketStoreState = {
      ...flowStore.__storeState,
      flowData: {
        ...flowStore.__storeState.flowData,
      },
      flows: [...flowStore.__storeState.flows],
    };
    (globalThis as any).__websocketStoreState.selectedFlow = "flow-1";
    (globalThis as any).__websocketStoreState.engineReconnectRequest = 0;
  });

  test("subscribes to catalog, cluster, and selected flow", () => {
    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    expect(useWebSocketClientMock).toHaveBeenCalledWith({
      enabled: true,
    });

    expect(client.subscribe).toHaveBeenNthCalledWith(
      1,
      {
        aggregate_ids: [["catalog"]],
        include_state: true,
        event_types: [
          "step_registered",
          "step_unregistered",
          "step_updated",
          "space_registered",
          "space_unregistered",
          "space_updated",
          "feed_registered",
          "feed_unregistered",
          "feed_updated",
          "schema_registered",
          "schema_unregistered",
          "schema_updated",
        ],
      },
      expect.any(Function)
    );

    expect(client.subscribe).toHaveBeenNthCalledWith(
      2,
      {
        aggregate_ids: [["cluster"]],
        include_state: true,
        event_types: ["step_health_changed"],
      },
      expect.any(Function)
    );

    expect(client.subscribe).toHaveBeenNthCalledWith(
      3,
      { event_types: ["flow_started"] },
      expect.any(Function)
    );

    expect(client.subscribe).toHaveBeenNthCalledWith(
      4,
      {
        aggregate_ids: [["flow", "flow-1"]],
        include_state: true,
        event_types: [
          "flow_started",
          "step_started",
          "step_completed",
          "step_failed",
          "step_skipped",
          "attribute_set",
          "flow_completed",
          "flow_failed",
          "flow_deactivated",
          "work_started",
          "work_succeeded",
          "work_failed",
          "work_not_completed",
          "work_retry_scheduled",
          "comp_started",
          "comp_succeeded",
          "comp_failed",
          "comp_retry_scheduled",
        ],
      },
      expect.any(Function)
    );
  });

  test("subscribes to flow summary when the list is visible", () => {
    const flowStore = require("@/app/store/flowStore");
    (globalThis as any).__websocketStoreState = {
      ...flowStore.__storeState,
      visibleFlowIDs: ["flow-1"],
      flows: [...flowStore.__storeState.flows],
    };

    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    expect(client.subscribe).toHaveBeenNthCalledWith(
      4,
      {
        aggregate_ids: [["flow", "flow-1"]],
        include_state: false,
        event_types: ["flow_started", "flow_completed", "flow_failed"],
      },
      expect.any(Function),
      { include_state: true }
    );
  });

  test("does not subscribe to selected flow when no flow is selected", () => {
    const flowStore = require("@/app/store/flowStore");
    (globalThis as any).__websocketStoreState = {
      ...flowStore.__storeState,
      selectedFlow: null,
      flows: [...flowStore.__storeState.flows],
    };

    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    expect(client.subscribe).toHaveBeenCalledTimes(3);
  });

  test("dispatches catalog events to step handlers", () => {
    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    const catalogHandler = client.subscribe.mock.calls[0][1];

    catalogHandler({
      type: "step_registered",
      data: { step: { id: "step-1" } },
    });
    catalogHandler({
      type: "step_unregistered",
      data: { step_id: "step-2" },
    });
    catalogHandler({
      type: "step_updated",
      data: { step: { id: "step-3" } },
    });
    catalogHandler({
      type: "space_registered",
      data: {
        space: { id: "risk", name: "Risk" },
        step_ids: ["step-1"],
      },
    });

    const flowStore = require("@/app/store/flowStore");
    expect(flowStore.__storeState.setSpace).toHaveBeenCalledWith(
      { id: "risk", name: "Risk" },
      ["step-1"]
    );
    expect(flowStore.__storeState.addStep).toHaveBeenCalledWith({
      id: "step-1",
    });
    expect(flowStore.__storeState.removeStep).toHaveBeenCalledWith("step-2");
    expect(flowStore.__storeState.updateStep).toHaveBeenCalledWith({
      id: "step-3",
    });
  });

  test("initializes catalog from subscribed state", () => {
    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    const catalogHandler = client.subscribe.mock.calls[0][1];
    catalogHandler({
      type: "subscribed",
      sub_id: "1",
      items: [
        {
          data: {
            steps: { "step-1": { id: "step-1" } },
            spaces: {
              defined: {
                risk: {
                  id: "risk",
                  name: "Risk",
                  selector: { language: "lua", source: "return true" },
                },
              },
              selected: { risk: ["step-1"] },
            },
          },
        },
      ],
    });

    const flowStore = require("@/app/store/flowStore");
    expect(flowStore.__storeState.setCatalogState).toHaveBeenCalledWith(
      { "step-1": { id: "step-1" } },
      {
        defined: {
          risk: {
            id: "risk",
            name: "Risk",
            selector: { language: "lua", source: "return true" },
          },
        },
        selected: { risk: ["step-1"] },
      },
      {},
      {}
    );
  });

  test("dispatches catalog events to feed handlers", () => {
    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    const catalogHandler = client.subscribe.mock.calls[0][1];
    catalogHandler({ type: "feed_registered", data: { feed: { id: "a" } } });
    catalogHandler({ type: "feed_updated", data: { feed: { id: "b" } } });
    catalogHandler({ type: "feed_unregistered", data: { feed_id: "c" } });

    const flowStore = require("@/app/store/flowStore");
    expect(flowStore.__storeState.setFeed).toHaveBeenCalledWith({ id: "a" });
    expect(flowStore.__storeState.setFeed).toHaveBeenCalledWith({ id: "b" });
    expect(flowStore.__storeState.removeFeed).toHaveBeenCalledWith("c");
  });

  test("dispatches catalog events to schema handlers", () => {
    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    const catalogHandler = client.subscribe.mock.calls[0][1];
    const order = { name: "order", schema: { type: "object" } };
    const total = { name: "total", schema: { type: "number" } };
    catalogHandler({
      type: "schema_registered",
      data: { schema: order },
    });
    catalogHandler({
      type: "schema_updated",
      data: { schema: total },
    });
    catalogHandler({
      type: "schema_unregistered",
      data: { name: "order" },
    });

    const flowStore = require("@/app/store/flowStore");
    expect(flowStore.__storeState.setSchema).toHaveBeenCalledWith(order);
    expect(flowStore.__storeState.setSchema).toHaveBeenCalledWith(total);
    expect(flowStore.__storeState.removeSchema).toHaveBeenCalledWith("order");
  });

  test("initializes health from cluster subscribed state", () => {
    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    const clusterHandler = client.subscribe.mock.calls[1][1];
    clusterHandler({
      type: "subscribed",
      sub_id: "1",
      items: [
        {
          data: {
            last_updated: "2024-01-01T00:00:00Z",
            nodes: {
              "node-1": {
                last_seen: "2024-01-01T00:00:00Z",
                health: { "step-1": { status: "healthy" } },
              },
            },
          },
        },
      ],
    });

    const flowStore = require("@/app/store/flowStore");
    expect(flowStore.__storeState.setHealthState).toHaveBeenCalledWith({
      "node-1": { "step-1": { status: "healthy" } },
    });
  });

  test("dispatches cluster events to health handlers", () => {
    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    const clusterHandler = client.subscribe.mock.calls[1][1];
    clusterHandler({
      type: "step_health_changed",
      data: { node_id: "node-1", step_id: "step-3", status: "healthy" },
    });

    const flowStore = require("@/app/store/flowStore");
    expect(flowStore.__storeState.updateStepHealth).toHaveBeenCalledWith(
      { nodeId: "node-1", stepId: "step-3" },
      "healthy",
      undefined
    );
  });

  test("dispatches flow summary events to flow store", () => {
    const flowStore = require("@/app/store/flowStore");
    (globalThis as any).__websocketStoreState = {
      ...flowStore.__storeState,
      visibleFlowIDs: ["flow-1"],
      flowData: {
        ...flowStore.__storeState.flowData,
      },
      flows: [...flowStore.__storeState.flows],
    };

    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    const summaryHandler = client.subscribe.mock.calls[3][1];
    const startedAt = Date.parse("2024-01-02T00:00:00Z");
    const completedAt = Date.parse("2024-01-03T00:00:00Z");
    const failedAt = Date.parse("2024-01-04T00:00:00Z");

    summaryHandler({
      type: "flow_started",
      data: { flow_id: "flow-2" },
      timestamp: startedAt,
    });
    summaryHandler({
      type: "flow_completed",
      data: { flow_id: "flow-1" },
      timestamp: completedAt,
    });
    summaryHandler({
      type: "flow_failed",
      data: { flow_id: "flow-1", error: "bad" },
      timestamp: failedAt,
    });

    expect(flowStore.__storeState.addFlow).toHaveBeenNthCalledWith(1, {
      id: "flow-2",
      status: "active",
      timestamp: "2024-01-02T00:00:00.000Z",
    });
    expect(flowStore.__storeState.addFlow).toHaveBeenNthCalledWith(2, {
      id: "flow-1",
      status: "completed",
      timestamp: "2024-01-03T00:00:00.000Z",
    });
    expect(flowStore.__storeState.addFlow).toHaveBeenNthCalledWith(3, {
      id: "flow-1",
      status: "failed",
      timestamp: "2024-01-04T00:00:00.000Z",
      error: "bad",
    });
  });

  test("dispatches flow events to execution and flow updates", () => {
    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    const flowHandler = client.subscribe.mock.calls[3][1];

    flowHandler({
      type: "flow_started",
      data: { flow_id: "flow-1", plan: { steps: { a: {} } } },
      timestamp: Date.parse("2024-01-05T00:00:00Z"),
    });
    flowHandler({
      type: "step_started",
      data: {
        flow_id: "flow-1",
        step_id: "step-1",
        inputs: {},
      },
      timestamp: Date.now(),
    });
    flowHandler({
      type: "step_completed",
      data: { flow_id: "flow-1", step_id: "step-1", outputs: {} },
      timestamp: Date.now(),
    });
    flowHandler({
      type: "step_failed",
      data: {
        flow_id: "flow-1",
        step_id: "step-2",
        error: "boom",
        inputs: { order: "123" },
        unsatisfied: ["payment"],
      },
      timestamp: Date.now(),
    });
    flowHandler({
      type: "step_skipped",
      data: {
        flow_id: "flow-1",
        step_id: "step-3",
        inputs: { order: "123" },
        unsatisfied: ["input"],
        reason: "required match did not match",
      },
      timestamp: Date.now(),
    });
    flowHandler({
      type: "attribute_set",
      data: {
        flow_id: "flow-1",
        step_id: "step-1",
        key: "result",
        value: { ok: true },
      },
    });
    flowHandler({
      type: "flow_completed",
      data: { flow_id: "flow-1" },
      timestamp: Date.parse("2024-01-06T00:00:00Z"),
    });
    flowHandler({
      type: "flow_failed",
      data: { flow_id: "flow-1", error: "bad" },
      timestamp: Date.parse("2024-01-07T00:00:00Z"),
    });

    const flowStore = require("@/app/store/flowStore");
    expect(flowStore.__storeState.initializeExecutions).toHaveBeenCalledWith(
      "flow-1",
      { steps: { a: {} } }
    );
    expect(flowStore.__storeState.addFlow).toHaveBeenNthCalledWith(1, {
      id: "flow-1",
      status: "active",
      timestamp: "2024-01-05T00:00:00.000Z",
    });
    expect(flowStore.__storeState.addFlow).toHaveBeenNthCalledWith(2, {
      id: "flow-1",
      status: "completed",
      timestamp: "2024-01-06T00:00:00.000Z",
    });
    expect(flowStore.__storeState.addFlow).toHaveBeenNthCalledWith(3, {
      id: "flow-1",
      status: "failed",
      timestamp: "2024-01-07T00:00:00.000Z",
      error: "bad",
    });
    expect(flowStore.__storeState.updateExecution).toHaveBeenCalledWith(
      "step-1",
      expect.objectContaining({
        status: "active",
      })
    );
    expect(flowStore.__storeState.updateExecution).toHaveBeenCalledWith(
      "step-2",
      expect.objectContaining({
        status: "failed",
        inputs: { order: "123" },
        unsatisfied: ["payment"],
      })
    );
    expect(flowStore.__storeState.updateExecution).toHaveBeenCalledWith(
      "step-3",
      expect.objectContaining({
        status: "skipped",
        inputs: { order: "123" },
        unsatisfied: ["input"],
        error_message: "required match did not match",
      })
    );
    expect(flowStore.__storeState.updateFlowData).toHaveBeenCalledWith(
      expect.objectContaining({
        state: expect.objectContaining({
          result: [{ value: { ok: true }, step: "step-1" }],
        }),
      })
    );
    expect(flowStore.__storeState.updateFlowData).toHaveBeenCalledWith(
      expect.objectContaining({
        status: "completed",
        completed_at: "2024-01-06T00:00:00.000Z",
      })
    );
    expect(flowStore.__storeState.updateFlowData).toHaveBeenCalledWith(
      expect.objectContaining({
        status: "failed",
        completed_at: "2024-01-07T00:00:00.000Z",
      })
    );
  });

  test("dispatches work item events to updateWorkItem", () => {
    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    const flowHandler = client.subscribe.mock.calls[3][1];
    flowHandler({
      type: "work_started",
      timestamp: Date.parse("2024-01-01T00:00:00Z"),
      data: {
        flow_id: "flow-1",
        step_id: "step-1",
        token: "token-1",
        inputs: { key: "value" },
      },
    });
    flowHandler({
      type: "work_succeeded",
      timestamp: Date.parse("2024-01-01T00:00:01Z"),
      data: {
        flow_id: "flow-1",
        step_id: "step-1",
        token: "token-2",
        outputs: { result: "done" },
        usage: { cost: 0.00002 },
      },
    });
    flowHandler({
      type: "work_failed",
      timestamp: Date.parse("2024-01-01T00:00:02Z"),
      data: {
        flow_id: "flow-1",
        step_id: "step-1",
        token: "token-3",
        error: "something went wrong",
        usage: { cost: 0.00003 },
      },
    });
    flowHandler({
      type: "work_not_completed",
      timestamp: Date.parse("2024-01-01T00:00:03Z"),
      data: {
        flow_id: "flow-1",
        step_id: "step-1",
        token: "token-4",
        error: "attempt failed",
        usage: { cost: 0 },
      },
    });
    flowHandler({
      type: "work_retry_scheduled",
      data: {
        flow_id: "flow-1",
        step_id: "step-1",
        token: "token-3",
        retry_count: 1,
        next_retry_at: "2025-01-01T00:00:00Z",
        error: "retry scheduled",
      },
    });

    const flowStore = require("@/app/store/flowStore");
    expect(flowStore.__storeState.updateWorkItem).toHaveBeenCalledWith(
      "step-1",
      "token-1",
      {
        status: "active",
        started_at: "2024-01-01T00:00:00.000Z",
        completed_at: undefined,
        inputs: { key: "value" },
        next_retry_at: undefined,
      }
    );
    expect(flowStore.__storeState.updateWorkItem).toHaveBeenCalledWith(
      "step-1",
      "token-2",
      {
        status: "succeeded",
        completed_at: "2024-01-01T00:00:01.000Z",
        outputs: { result: "done" },
        usage: { cost: 0.00002 },
      }
    );
    expect(flowStore.__storeState.updateWorkItem).toHaveBeenCalledWith(
      "step-1",
      "token-3",
      {
        status: "failed",
        completed_at: "2024-01-01T00:00:02.000Z",
        error: "something went wrong",
        usage: { cost: 0.00003 },
      }
    );
    expect(flowStore.__storeState.updateWorkItem).toHaveBeenCalledWith(
      "step-1",
      "token-4",
      {
        status: "not_completed",
        completed_at: "2024-01-01T00:00:03.000Z",
        error: "attempt failed",
        usage: { cost: 0 },
      }
    );
    expect(flowStore.__storeState.updateWorkItem).toHaveBeenCalledWith(
      "step-1",
      "token-3",
      {
        status: "pending",
        retry_count: 1,
        next_retry_at: "2025-01-01T00:00:00Z",
        error: "retry scheduled",
      }
    );
  });

  test("marks selected flow missing when subscribed state is empty", () => {
    const client = makeClient();
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    const flowHandler = client.subscribe.mock.calls[3][1];
    flowHandler({
      type: "subscribed",
      sub_id: "2",
      items: [],
    });

    const flowStore = require("@/app/store/flowStore");
    expect(flowStore.__storeState.setFlowNotFound).toHaveBeenCalledWith(
      "flow-1"
    );
    expect(flowStore.__storeState.updateFlowData).not.toHaveBeenCalled();
  });

  test("writes socket connection status to store", () => {
    const client = makeClient({
      connectionStatus: "reconnecting",
      reconnectAttempt: 2,
    });
    useWebSocketClientMock.mockReturnValue(client);

    render(
      <WebSocketProvider>
        <div>child</div>
      </WebSocketProvider>
    );

    const flowStore = require("@/app/store/flowStore");
    expect(flowStore.__storeState.setEngineSocketStatus).toHaveBeenCalledWith(
      "reconnecting",
      2
    );
  });
});
