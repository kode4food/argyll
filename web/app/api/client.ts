import { useAuthStore } from "@/app/store/authStore";
import {
  Schema,
  ExecutionPlan,
  Feed,
  FeedResponse,
  AgentCapabilities,
  AgentChatReply,
  AgentChatRequest,
  ProblemDetails,
  QueryFlowsResponse,
  QueryFlowsRequest,
  Space,
  SpacePreviewResponse,
  Step,
} from "./types";
import { fromGoalSets, GoalSets } from "./goals";

const REQUEST_TIMEOUT_MS = 30000;
const HTTP_UNAUTHORIZED = 401;
const CHAT_TIMEOUT_MS = 180000;

export interface StartFlowRequest {
  id: string;
  goalSteps: GoalSets;
  initialState: Record<string, unknown[]>;
  spaceId?: string;
}

export interface ExecutionPlanOptions {
  goalSteps: GoalSets;
  initialState?: Record<string, any[]>;
  spaceId?: string;
  signal?: AbortSignal;
}

// Escape the name so characters such as ? and # remain part of it
const schemaPath = (name: string): string =>
  `/engine/schemas/${encodeURIComponent(name)}`;

// ProblemError carries the problem details of a failed request
export class ProblemError extends Error {
  readonly problem: ProblemDetails;

  constructor(message: string, problem: ProblemDetails) {
    super(message);
    this.name = "ProblemError";
    this.problem = problem;
  }
}

export class ArgyllApi {
  private readonly baseURL: string;

  constructor(baseURL: string = "") {
    this.baseURL = baseURL;
  }

  private async request<T>(
    path: string,
    init: RequestInit = {},
    timeoutMs = REQUEST_TIMEOUT_MS
  ): Promise<T> {
    const timeout = AbortSignal.timeout(timeoutMs);
    const signal = init.signal
      ? AbortSignal.any([init.signal, timeout])
      : timeout;
    const { token, isEnabled, login } = useAuthStore.getState();
    const response = await fetch(this.baseURL + path, {
      ...init,
      signal,
      headers: {
        "Content-Type": "application/json",
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        ...init.headers,
      },
    });
    const data = await response.json().catch(() => null);

    if (response.status === HTTP_UNAUTHORIZED && isEnabled) {
      void login().catch((error: unknown) =>
        console.error("Sign-in failed", error)
      );
    }
    if (!response.ok) {
      const problem: ProblemDetails =
        data && typeof data === "object" ? data : {};
      throw new ProblemError(
        problem.detail ||
          problem.title ||
          `${response.status} ${response.statusText}`,
        problem
      );
    }

    return data as T;
  }

  async registerStep(step: Step): Promise<Step> {
    const response = await this.request<{ step: Step }>("/engine/steps", {
      method: "POST",
      body: JSON.stringify(step),
    });
    return response.step;
  }

  async updateStep(stepId: string, step: Step): Promise<Step> {
    const response = await this.request<{ step: Step }>(
      `/engine/steps/${stepId}`,
      {
        method: "PUT",
        body: JSON.stringify(step),
      }
    );
    return response.step;
  }

  async registerSpace(space: Space): Promise<Space> {
    const response = await this.request<{ space: Space }>("/engine/spaces", {
      method: "POST",
      body: JSON.stringify(space),
    });
    return response.space;
  }

  async updateSpace(spaceId: string, space: Space): Promise<Space> {
    const response = await this.request<{ space: Space }>(
      `/engine/spaces/${spaceId}`,
      {
        method: "PUT",
        body: JSON.stringify(space),
      }
    );
    return response.space;
  }

  async previewSpace(space: Space): Promise<SpacePreviewResponse> {
    const response = await this.request<SpacePreviewResponse>(
      "/engine/spaces/preview",
      {
        method: "POST",
        body: JSON.stringify(space),
      }
    );
    return { ...response, step_ids: response.step_ids ?? [] };
  }

  async unregisterSpace(spaceId: string): Promise<void> {
    await this.request(`/engine/spaces/${spaceId}`, { method: "DELETE" });
  }

  async listAgentCapabilities(
    signal?: AbortSignal
  ): Promise<AgentCapabilities> {
    const response = await this.request<AgentCapabilities>(
      "/engine/agents/capabilities",
      { signal }
    );
    return { ...response, providers: response.providers ?? [] };
  }

  async chatWithAgent(
    request: AgentChatRequest,
    signal?: AbortSignal
  ): Promise<AgentChatReply> {
    return this.request<AgentChatReply>(
      "/chat",
      { method: "POST", body: JSON.stringify(request), signal },
      CHAT_TIMEOUT_MS
    );
  }

  async getFeed(feedId: string): Promise<FeedResponse> {
    return this.request(`/engine/feeds/${feedId}`);
  }

  async checkAccess(): Promise<void> {
    await this.request("/engine/health");
  }

  async registerFeed(feed: Feed): Promise<Feed> {
    const response = await this.request<{ feed: Feed }>("/engine/feeds", {
      method: "POST",
      body: JSON.stringify(feed),
    });
    return response.feed;
  }

  async updateFeed(feedId: string, feed: Feed): Promise<Feed> {
    const response = await this.request<{ feed: Feed }>(
      `/engine/feeds/${feedId}`,
      {
        method: "PUT",
        body: JSON.stringify(feed),
      }
    );
    return response.feed;
  }

  async unregisterFeed(feedId: string): Promise<void> {
    await this.request(`/engine/feeds/${feedId}`, { method: "DELETE" });
  }

  async registerSchema(schema: Schema): Promise<Schema> {
    const response = await this.request<{ schema: Schema }>("/engine/schemas", {
      method: "POST",
      body: JSON.stringify(schema),
    });
    return response.schema;
  }

  async updateSchema(schema: Schema): Promise<Schema> {
    const response = await this.request<{ schema: Schema }>(
      schemaPath(schema.name),
      {
        method: "PUT",
        body: JSON.stringify(schema),
      }
    );
    return response.schema;
  }

  async unregisterSchema(name: string): Promise<void> {
    await this.request(schemaPath(name), { method: "DELETE" });
  }

  async startFlow(request: StartFlowRequest): Promise<unknown> {
    const { id, goalSteps, initialState, spaceId } = request;
    return this.request("/engine/flows", {
      method: "POST",
      body: JSON.stringify({
        id,
        goals: fromGoalSets(goalSteps),
        init: initialState,
        ...(spaceId && { space_id: spaceId }),
      }),
    });
  }

  async queryFlows(request: QueryFlowsRequest): Promise<QueryFlowsResponse> {
    return this.request("/engine/flows/query", {
      method: "POST",
      body: JSON.stringify(request),
    });
  }

  async listFlowsPage(opts?: {
    limit?: number;
    cursor?: string;
  }): Promise<QueryFlowsResponse> {
    return this.queryFlows({
      limit: opts?.limit,
      cursor: opts?.cursor,
    });
  }

  async getExecutionPlan(
    request: ExecutionPlanOptions
  ): Promise<ExecutionPlan> {
    const { goalSteps, initialState = {}, spaceId, signal } = request;
    return this.request("/engine/plan", {
      method: "POST",
      body: JSON.stringify({
        goals: fromGoalSets(goalSteps),
        init: initialState,
        ...(spaceId && { space_id: spaceId }),
      }),
      signal,
    });
  }
}
