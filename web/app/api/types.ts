export type FlowStatus =
  "pending" | "active" | "completed" | "failed" | "stopped";

export type StepStatus =
  "pending" | "active" | "completed" | "skipped" | "failed";

export type WorkStatus =
  | "pending"
  | "active"
  | "succeeded"
  | "failed"
  | "not_completed"
  | "compensate_pending"
  | "compensating"
  | "compensated"
  | "compensate_failed";

export type HealthStatus = "healthy" | "unhealthy" | "unconfigured" | "unknown";
export type StepType = "service" | "script" | "flow" | "agent";

export type ActionMode = "sync" | "async";
export type Handling = "standard" | "memoized" | "compensated";
export type HTTPMethod = "GET" | "POST" | "PUT" | "DELETE";

export const DEFAULT_HTTP_METHOD: HTTPMethod = "POST";

export const SCRIPT_LANGUAGE_ARGYLL = "argyll";
export const SCRIPT_LANGUAGE_LUA = "lua";

export enum AttributeRole {
  Required = "required",
  Optional = "optional",
  Const = "const",
  Meta = "meta",
  Feed = "feed",
  Output = "output",
  Metric = "metric",
}

// A producer supplies its Attribute's value to the Flow, as an output or a metric
export const isProducerRole = (role?: AttributeRole): boolean =>
  role === AttributeRole.Output || role === AttributeRole.Metric;

export interface MappingConfig {
  name?: string;
  selector?: ScriptConfig;
}

export type InputCollect = "first" | "last" | "some" | "all" | "none";

export interface RequiredConfig {
  collect?: InputCollect;
  for_each?: boolean;
  match?: ScriptConfig;
  mapping?: MappingConfig;
}

export interface OptionalConfig {
  collect?: InputCollect;
  for_each?: boolean;
  match?: ScriptConfig;
  default?: string;
  deadline?: number;
  mapping?: MappingConfig;
}

export interface ConstConfig {
  value: string;
}

const META_KEY_FLOW_ID = "flow_id";
const META_KEY_STEP_ID = "step_id";
const META_KEY_WORK_TOKEN = "work_token";
const META_KEY_WEBHOOK_URL = "webhook_url";
export const META_KEY_PARENT_FLOW_ID = "parent_flow_id";
const META_KEY_PARENT_STEP_ID = "parent_step_id";
const META_KEY_PARENT_WORK_TOKEN = "parent_work_token";

export const META_KEYS = [
  META_KEY_FLOW_ID,
  META_KEY_STEP_ID,
  META_KEY_WORK_TOKEN,
  META_KEY_WEBHOOK_URL,
  META_KEY_PARENT_FLOW_ID,
  META_KEY_PARENT_STEP_ID,
  META_KEY_PARENT_WORK_TOKEN,
] as const;

export interface MetaConfig {
  key: string;
}

export interface FeedConfig {
  id: string;
}

export interface OutputConfig {
  mapping?: MappingConfig;
}

export const METRIC_SELECTORS = [
  "succeeded",
  "skipped",
  "elapsed",
  "work.items",
  "work.failed",
  "work.attempts.total",
  "work.attempts.average",
  "work.attempts.min",
  "work.attempts.max",
  "work.usage",
  "work.usage.input_tokens",
  "work.usage.output_tokens",
  "work.usage.cost",
] as const;

export interface MetricConfig {
  selector: ScriptConfig;
}

export interface AttributeSpec {
  role: AttributeRole;
  required?: RequiredConfig;
  optional?: OptionalConfig;
  const?: ConstConfig;
  meta?: MetaConfig;
  feed?: FeedConfig;
  output?: OutputConfig;
  metric?: MetricConfig;
  compensated?: boolean;
}

export interface HTTPAction {
  endpoint: string;
  method?: HTTPMethod;
  timeout?: number;
  mode?: ActionMode;
}

export interface HTTPConfig {
  invoke: HTTPAction;
  compensate?: HTTPAction;
  health?: string;
}

export interface ScriptConfig {
  language: string;
  source: string;
}

// A chain of fallback goal sets: every one of `steps` must succeed, and `else`
// is attempted only when `steps` becomes impossible
export interface Goals {
  steps: string[];
  else?: Goals;
}

export interface FlowConfig {
  goals: Goals;
  space_id?: string;
}

export interface AgentCapabilities {
  providers: AgentProvider[];
  problems?: ProblemDetails[];
}

export interface ProblemDetails {
  type?: string;
  title?: string;
  detail?: string;
  instance?: string;
  errors?: ProblemFieldError[];
  status?: number;
}

export interface ProblemFieldError {
  detail: string;
  pointer?: string;
}

export interface AgentProvider {
  provider: string;
  models: AgentModel[];
  mcp: MCPServer[];
}

export interface AgentModel {
  id: string;
  efforts?: string[];
}

export type ChatRole = "user" | "assistant";

export interface ChatMessage {
  role: ChatRole;
  content: string;
  action?: ChatAction;
}

// What the web UI shows while the user chats
export interface ChatView {
  space_id?: string;
  flow_id?: string;
  goals?: Goals;
  init?: Record<string, unknown[]>;
  locale?: string;
}

export interface AgentChatRequest {
  provider: string;
  model: string;
  summary?: string;
  messages: ChatMessage[];
  view?: ChatView;
}

export type ChatAction =
  | { type: "open_overview"; space_id?: string }
  | { type: "open_flow"; flow_id: string }
  | { type: "select_goals"; goals: Goals }
  | { type: "open_step"; step_id: string }
  | { type: "open_space"; space_id?: string }
  | { type: "open_feed"; feed_id?: string };

export type ChatActionType = ChatAction["type"];

export interface AgentChatReply {
  reply: string;
  summary?: string;
  summarized?: number;
  action?: ChatAction;
  usage: Record<string, number>;
}

// An MCP server an Agent may use, limited to `tools` when they are listed
export interface MCPServer {
  server: string;
  tools?: string[];
}

export interface AgentConfig {
  provider: string;
  model: string;
  effort?: string;
  prologue: string;
  max_turns: number;
  max_tokens: number;
  timeout?: number;
  mcp?: MCPServer[];
}

export interface WorkConfig {
  max_retries?: number;
  init_backoff?: number;
  max_backoff?: number;
  backoff_type?: "fixed" | "linear" | "exponential";
  parallelism?: number;
  memo_ttl?: number;
}

export interface Step {
  id: string;
  name: string;
  description?: string;
  type: StepType;
  attributes: Record<string, AttributeSpec>;
  tags?: string[];
  predicate?: ScriptConfig;
  work_config?: WorkConfig;
  handling?: Handling;

  // Type-specific configurations
  http?: HTTPConfig;
  script?: ScriptConfig;
  flow?: FlowConfig;
  agent?: AgentConfig;
}

export interface Dependencies {
  providers: string[];
  consumers: string[];
}

export interface ExcludedSteps {
  satisfied?: Record<string, string[]>;
  blocked?: Record<string, string[]>;
  missing?: Record<string, string[]>;
}

export interface ExecutionPlan {
  goals: Goals;
  required: string[];
  steps: Record<string, Step>;
  attributes: Record<string, Dependencies>;
  excluded?: ExcludedSteps;
}

export interface FlowContext {
  id: string;
  status: FlowStatus;
  state: Record<string, AttributeValue[]>;
  error_state?: {
    message: string;
    step_id: string;
    timestamp: string;
  };
  plan?: ExecutionPlan;
  started_at: string;
  completed_at?: string;
  deactivated_at?: string;
}

export interface WorkState {
  token: string;
  status: WorkStatus;
  started_at?: string;
  completed_at?: string;
  inputs: Record<string, any>;
  outputs?: Record<string, any>;
  usage?: Record<string, number>;
  error?: string;
  retry_count: number;
  next_retry_at?: string;
}

export interface ExecutionResult {
  step_id: string;
  flow_id: string;
  status: StepStatus;
  inputs: Record<string, any>;
  outputs?: Record<string, any>;
  unsatisfied?: string[];
  error_message?: string;
  started_at: string;
  completed_at?: string;
  duration_ms?: number;
  work_items?: Record<string, WorkState>;
}

export interface StepHealth {
  status: HealthStatus;
  error?: string;
}

export interface NodeStepHealth extends StepHealth {
  nodeId: string;
}

export interface NodeState {
  last_seen: string;
  health: Record<string, StepHealth>;
}

export interface Space {
  id: string;
  name: string;
  description?: string;
  selector?: ScriptConfig;
  qbe?: string[][];
}

export interface SpacePreviewResponse {
  space: Space & { selector: ScriptConfig };
  step_ids: string[];
}

export interface Feed {
  id: string;
  name: string;
  description?: string;
  value: string;
  fold: ScriptConfig;
  attributes: string[];
  space_id?: string;
}

// The JSON Schema registered for an Attribute name. Names with a Schema are
// typed, and every other name accepts any JSON value
export interface Schema {
  name: string;
  description?: string;
  schema: unknown;
}

export interface FeedState {
  id: string;
  version: string;
  value: any;
  last_updated: string;
}

export interface FeedResponse {
  feed: Feed;
  state: FeedState;
}

export interface AttributeValue {
  value: any;
  step?: string;
  set_at?: string;
}

export interface FlowSummary {
  id: string;
  status: FlowStatus;
  timestamp: string;
  error?: string;
}

export interface QueryFlowsItem extends FlowSummary {
  tags?: string[];
}

export interface QueryFlowsResponse {
  flows: QueryFlowsItem[];
  count: number;
  has_more?: boolean;
  next_cursor?: string;
}

export interface QueryFlowsRequest {
  id_prefix?: string;
  tags?: string[];
  statuses?: FlowStatus[];
  limit?: number;
  cursor?: string;
}
