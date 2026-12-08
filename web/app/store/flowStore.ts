import { create } from "zustand";
import { devtools, persist, createJSONStorage } from "zustand/middleware";
import {
  Schema,
  ExecutionPlan,
  ExecutionResult,
  Feed,
  FeedState,
  FlowContext,
  FlowSummary,
  Space,
  Step,
  WorkState,
} from "@/app/api";
import { ConnectionStatus } from "@/app/types/websocket";
import { isValidTimestamp } from "@/utils/dates";
import { isDevServer } from "@/utils/env";
import {
  buildExecutionList,
  buildFlowContext,
  compareByName,
  compareFlows,
  computeResolvedAttributes,
  FlowStateUpdate,
  mergeResolvedAttributes,
  toFlowSummaryFromState,
  toStepMap,
  updateExistingStepList,
  upsertFlowList,
  upsertStepList,
} from "./flowStoreHelpers";
import { loadFlowsImpl, loadMoreFlowsImpl } from "./flowStoreLoaders";
import {
  NodeHealth,
  sortNodeIds,
  StepHealthInfo,
  toStepHealthMap,
} from "./flowStoreHealthHelpers";
import {
  assignStepSpaces,
  CatalogSpaces,
  toCatalogSpaceState,
} from "./flowStoreSpaceHelpers";
import { mergeWorkItem } from "./flowStoreWorkHelpers";

export type { CatalogSpaces, NodeHealth, StepHealthInfo };

export interface StepRef {
  nodeId: string;
  stepId: string;
}

declare global {
  interface Window {
    flowStore?: typeof useFlowStore;
  }
}

interface FlowState {
  steps: Step[];
  spaces: Space[];
  // Step IDs each Space selects, projected by the engine
  spaceSelection: Record<string, Set<string>>;
  feeds: Feed[];
  // Feeds whose folded values are streamed while they are being viewed, by ID
  watchedFeeds: Record<string, FeedState>;
  schemas: Schema[];
  healthByNode: Record<string, Record<string, StepHealthInfo>>;
  stepHealth: Record<string, StepHealthInfo>;
  healthNodeIds: string[];
  flows: FlowSummary[];
  visibleFlowIDs: string[];
  flowsCursor: string | null;
  flowsHasMore: boolean;
  flowsLoading: boolean;
  selectedFlow: string | null;
  selectedSpaceId: string | null;
  flowData: FlowContext | null;
  executions: ExecutionResult[];
  resolvedAttributes: string[];
  loading: boolean;
  error: string | null;
  flowNotFound: boolean;
  engineConnectionStatus: ConnectionStatus;
  engineReconnectAttempt: number;
  engineReconnectRequest: number;
  loadFlows: () => Promise<void>;
  loadMoreFlows: () => Promise<void>;
  addStep: (step: Step) => void;
  upsertStep: (step: Step) => void;
  updateStep: (step: Step) => void;
  removeStep: (stepId: string) => void;
  addFlow: (flow: FlowSummary) => void;
  removeFlow: (flowId: string) => void;
  selectFlow: (flowId: string | null) => void;
  setSelectedSpaceId: (spaceId: string | null) => void;
  setFlowNotFound: (flowId: string) => void;
  updateFlowData: (update: Partial<FlowContext>) => void;
  updateStepHealth: (ref: StepRef, health: string, error?: string) => void;
  initializeExecutions: (flowId: string, plan: ExecutionPlan) => void;
  updateExecution: (stepId: string, updates: Partial<ExecutionResult>) => void;
  updateWorkItem: (
    stepId: string,
    token: string,
    updates: Partial<WorkState>
  ) => void;
  setEngineSocketStatus: (
    status: ConnectionStatus,
    reconnectAttempt: number
  ) => void;
  requestEngineReconnect: () => void;
  setVisibleFlowIDs: (flowIDs: string[]) => void;
  setStepSpaces: (stepId: string, spaces: string[]) => void;
  setSpace: (space: Space, stepIds: string[]) => void;
  removeSpace: (spaceId: string) => void;
  setFeed: (feed: Feed) => void;
  removeFeed: (feedId: string) => void;
  setWatchedFeeds: (states: Record<string, FeedState>) => void;
  setWatchedFeed: (state: FeedState) => void;
  setSchema: (schema: Schema) => void;
  removeSchema: (name: string) => void;
  setCatalogState: (
    steps: Record<string, Step>,
    spaces?: CatalogSpaces,
    feeds?: Record<string, Feed>,
    schemas?: Record<string, Schema>
  ) => void;
  setHealthState: (
    healthByNode: Record<string, Record<string, StepHealthInfo>>
  ) => void;
  setFlowState: (state: FlowStateUpdate) => void;
}

export const useFlowStore = create<FlowState>()(
  devtools(
    persist(
      (set, get) => ({
        steps: [],
        spaces: [],
        spaceSelection: {},
        feeds: [],
        watchedFeeds: {},
        schemas: [],
        healthByNode: {},
        stepHealth: {},
        healthNodeIds: [],
        flows: [],
        visibleFlowIDs: [],
        flowsCursor: null,
        flowsHasMore: false,
        flowsLoading: false,
        selectedFlow: null,
        selectedSpaceId: null,
        flowData: null,
        executions: [],
        resolvedAttributes: [],
        loading: false,
        error: null,
        flowNotFound: false,
        engineConnectionStatus: "connecting",
        engineReconnectAttempt: 0,
        engineReconnectRequest: 0,

        loadFlows: async () => {
          if (get().flowsLoading) return;
          await loadFlowsImpl((update) => set(update));
        },

        loadMoreFlows: async () => {
          const { flowsLoading, flowsHasMore, flowsCursor, flows } = get();
          if (flowsLoading || !flowsHasMore) return;
          await loadMoreFlowsImpl((update) => set(update), flowsCursor, flows);
        },

        setSelectedSpaceId: (spaceId: string | null) => {
          set({ selectedSpaceId: spaceId });
        },

        selectFlow: (flowId: string | null) => {
          const { selectedFlow: currentSelected, flowData: currentFlowData } =
            get();

          if (
            flowId &&
            flowId === currentSelected &&
            currentFlowData?.id === flowId
          ) {
            return;
          }

          set({
            selectedFlow: flowId,
            flowNotFound: false,
            error: null,
            flowData: null,
            executions: [],
            resolvedAttributes: [],
            loading: !!flowId,
          });
        },

        setFlowNotFound: (flowId: string) => {
          if (get().selectedFlow !== flowId) {
            return;
          }

          set({
            flowData: null,
            executions: [],
            resolvedAttributes: [],
            loading: false,
            flowNotFound: true,
          });
        },

        addStep: (step: Step) => {
          set((state) => ({
            steps: upsertStepList(state.steps, step),
          }));
        },

        upsertStep: (step: Step) => {
          set((state) => ({
            steps: upsertStepList(state.steps, step),
          }));
        },

        updateStep: (step: Step) => {
          set((state) => {
            const updatedSteps = updateExistingStepList(state.steps, step);
            if (updatedSteps === state.steps) {
              return state;
            }
            return { steps: updatedSteps };
          });
        },

        removeStep: (stepId: string) => {
          const { steps, stepHealth } = get();
          const { [stepId]: removed, ...newHealthRecord } = stepHealth;
          set({
            steps: steps.filter((s) => s.id !== stepId),
            stepHealth: newHealthRecord,
          });
        },

        addFlow: (flow: FlowSummary) => {
          set({
            flows: upsertFlowList(get().flows, flow).sort(compareFlows),
          });
        },

        removeFlow: (flowId: string) => {
          const { flows } = get();
          set({ flows: flows.filter((w) => w.id !== flowId) });
        },

        updateFlowData: (update: Partial<FlowContext>) => {
          const { flowData, resolvedAttributes } = get();
          if (!flowData) {
            return;
          }

          const updatedFlow = { ...flowData, ...update };
          const newResolvedAttrs = mergeResolvedAttributes(
            resolvedAttributes,
            update.state
          );

          set({
            flowData: updatedFlow,
            resolvedAttributes: newResolvedAttrs,
          });
        },

        updateStepHealth: (ref: StepRef, health: string, error?: string) => {
          const { nodeId, stepId } = ref;
          const { healthByNode, healthNodeIds, steps } = get();
          const stepsById = toStepMap(steps);
          const nextNodeIds = healthNodeIds.includes(nodeId)
            ? healthNodeIds
            : sortNodeIds([...healthNodeIds, nodeId]);
          const nextHealthByNode = {
            ...healthByNode,
            [nodeId]: {
              ...(healthByNode[nodeId] || {}),
              [stepId]: {
                status: health,
                ...(error && { error }),
              },
            },
          };
          set({
            healthByNode: nextHealthByNode,
            healthNodeIds: nextNodeIds,
            stepHealth: toStepHealthMap(nextHealthByNode, stepsById),
          });
        },

        initializeExecutions: (flowId: string, plan: ExecutionPlan) => {
          if (!plan?.steps) {
            set({ executions: [] });
            return;
          }

          const executions: ExecutionResult[] = Object.keys(plan.steps).map(
            (stepId) => ({
              step_id: stepId,
              flow_id: flowId,
              status: "pending",
              inputs: {},
              started_at: "",
            })
          );

          set({ executions });
        },

        updateExecution: (
          stepId: string,
          updates: Partial<ExecutionResult>
        ) => {
          const { executions, resolvedAttributes } = get();
          const index = executions.findIndex((e) => e.step_id === stepId);
          if (index >= 0) {
            const updated = [...executions];
            updated[index] = { ...updated[index], ...updates };

            const newResolvedAttrs = mergeResolvedAttributes(
              resolvedAttributes,
              updates.outputs
            );

            set({ executions: updated, resolvedAttributes: newResolvedAttrs });
          }
        },

        updateWorkItem: (
          stepId: string,
          token: string,
          updates: Partial<WorkState>
        ) => {
          const { executions } = get();
          const index = executions.findIndex((e) => e.step_id === stepId);
          if (index < 0) return;

          const updated = [...executions];
          updated[index] = mergeWorkItem(executions[index], token, updates);

          set({ executions: updated });
        },

        setEngineSocketStatus: (
          status: ConnectionStatus,
          reconnectAttempt: number
        ) => {
          set({
            engineConnectionStatus: status,
            engineReconnectAttempt: reconnectAttempt,
          });
        },

        requestEngineReconnect: () => {
          set((state) => ({
            engineReconnectRequest: state.engineReconnectRequest + 1,
          }));
        },

        setSpace: (space: Space, stepIds: string[]) => {
          set((state) => ({
            spaces: [
              ...state.spaces.filter((s) => s.id !== space.id),
              space,
            ].sort(compareByName),
            spaceSelection: {
              ...state.spaceSelection,
              [space.id]: new Set(stepIds),
            },
          }));
        },

        removeSpace: (spaceId: string) => {
          set((state) => {
            const selection = { ...state.spaceSelection };
            delete selection[spaceId];
            return {
              spaces: state.spaces.filter((s) => s.id !== spaceId),
              spaceSelection: selection,
            };
          });
        },

        setFeed: (feed: Feed) => {
          set((state) => ({
            feeds: [...state.feeds.filter((f) => f.id !== feed.id), feed].sort(
              compareByName
            ),
          }));
        },

        removeFeed: (feedId: string) => {
          set((state) => ({
            feeds: state.feeds.filter((f) => f.id !== feedId),
          }));
        },

        setWatchedFeeds: (watchedFeeds: Record<string, FeedState>) => {
          set({ watchedFeeds });
        },

        setWatchedFeed: (feed: FeedState) => {
          set((state) => ({
            watchedFeeds: { ...state.watchedFeeds, [feed.id]: feed },
          }));
        },

        setSchema: (schema: Schema) => {
          set((state) => ({
            schemas: [
              ...state.schemas.filter((s) => s.name !== schema.name),
              schema,
            ].sort(compareByName),
          }));
        },

        removeSchema: (name: string) => {
          set((state) => ({
            schemas: state.schemas.filter((s) => s.name !== name),
          }));
        },

        setStepSpaces: (stepId: string, spaces: string[]) => {
          set((state) => ({
            spaceSelection: assignStepSpaces(
              state.spaceSelection,
              stepId,
              spaces
            ),
          }));
        },

        setVisibleFlowIDs: (flowIDs: string[]) => {
          const { visibleFlowIDs } = get();
          if (
            flowIDs.length === visibleFlowIDs.length &&
            flowIDs.every((id, i) => id === visibleFlowIDs[i])
          ) {
            return;
          }
          set({ visibleFlowIDs: flowIDs });
        },

        setCatalogState: (steps, spaces, feeds, schemas) => {
          const nextSteps = Object.values(steps).sort(compareByName);
          const selected = get().selectedSpaceId;
          // A remembered Space may have been deleted since it was chosen
          const stale = spaces && selected && !spaces.defined?.[selected];
          set({
            steps: nextSteps,
            ...(feeds && { feeds: Object.values(feeds).sort(compareByName) }),
            ...(schemas && {
              schemas: Object.values(schemas).sort(compareByName),
            }),
            ...(spaces && toCatalogSpaceState(spaces)),
            ...(stale && { selectedSpaceId: null }),
            stepHealth: toStepHealthMap(
              get().healthByNode,
              toStepMap(nextSteps)
            ),
          });
        },

        setHealthState: (healthByNode) => {
          const stepsById = toStepMap(get().steps);
          set({
            healthByNode,
            healthNodeIds: sortNodeIds(Object.keys(healthByNode)),
            stepHealth: toStepHealthMap(healthByNode, stepsById),
          });
        },

        setFlowState: (state) => {
          const { selectedFlow, flows } = get();
          if (!selectedFlow || state.id !== selectedFlow) {
            return;
          }
          const flowData = buildFlowContext(state);
          const executions = buildExecutionList(state);
          set({
            flowData,
            flows: upsertFlowList(flows, toFlowSummaryFromState(state)).sort(
              compareFlows
            ),
            executions,
            resolvedAttributes: computeResolvedAttributes(
              flowData.state ?? {},
              executions
            ),
            loading: false,
            flowNotFound: false,
          });
        },
      }),
      {
        name: "flowStore",
        storage: createJSONStorage(() => localStorage),
        partialize: ({ selectedSpaceId }) => ({ selectedSpaceId }),
      }
    ),
    { name: "FlowStore" }
  )
);

if (isDevServer) {
  window.flowStore = useFlowStore;
}

const isCompensating = (flow: FlowContext | null): boolean =>
  flow?.status === "failed" && !isValidTimestamp(flow.deactivated_at);

// State selectors
export const useSteps = () => useFlowStore((state) => state.steps);
export const useSpaces = () => useFlowStore((state) => state.spaces);
export const useFeeds = () => useFlowStore((state) => state.feeds);
export const useWatchedFeeds = () =>
  useFlowStore((state) => state.watchedFeeds);
export const useSchemas = () => useFlowStore((state) => state.schemas);
export const useAttributeSchema = (name: string) =>
  useFlowStore(
    (state) => state.schemas.find((schema) => schema.name === name)?.schema
  );
export const useSpaceSelection = () =>
  useFlowStore((state) => state.spaceSelection);
export const useFlows = () => useFlowStore((state) => state.flows);
export const useFlowsHasMore = () =>
  useFlowStore((state) => state.flowsHasMore);
export const useFlowsLoading = () =>
  useFlowStore((state) => state.flowsLoading);
export const useSelectedFlow = () =>
  useFlowStore((state) => state.selectedFlow);
export const useSelectedSpaceId = () =>
  useFlowStore((state) => state.selectedSpaceId);
export const useSetSelectedSpaceId = () =>
  useFlowStore((state) => state.setSelectedSpaceId);
export const useFlowData = () => useFlowStore((state) => state.flowData);
export const useExecutions = () => useFlowStore((state) => state.executions);
export const useFlowCompensating = () =>
  useFlowStore((state) => isCompensating(state.flowData));
export const useResolvedAttributes = () =>
  useFlowStore((state) => state.resolvedAttributes);
export const useFlowLoading = () => useFlowStore((state) => state.loading);
export const useFlowError = () => useFlowStore((state) => state.error);
export const useFlowNotFound = () =>
  useFlowStore((state) => state.flowNotFound);
export const useEngineConnectionStatus = () =>
  useFlowStore((state) => state.engineConnectionStatus);
export const useEngineReconnectAttempt = () =>
  useFlowStore((state) => state.engineReconnectAttempt);
export const useRequestEngineReconnect = () =>
  useFlowStore((state) => state.requestEngineReconnect);

// Action selectors
type ActionKeys =
  | "loadFlows"
  | "loadMoreFlows"
  | "addFlow"
  | "removeFlow"
  | "selectFlow"
  | "setVisibleFlowIDs"
  | "upsertStep";

const createActionHook =
  <K extends ActionKeys>(key: K) =>
  () =>
    useFlowStore((state) => state[key]);

export const useLoadFlows = createActionHook("loadFlows");
export const useLoadMoreFlows = createActionHook("loadMoreFlows");
export const useAddFlow = createActionHook("addFlow");
export const useRemoveFlow = createActionHook("removeFlow");
export const useSelectFlow = createActionHook("selectFlow");
export const useSetVisibleFlowIDs = createActionHook("setVisibleFlowIDs");
export const useUpsertStep = createActionHook("upsertStep");
