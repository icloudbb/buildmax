import type { Question } from "@buildmax/gui"
// --- Entity types ---

/** Space-owned Agent execution thread. Backend: Task. */
export interface Task {
  id: string
  conversationId?: string
  sessionId?: string
  title: string
  status: "pending" | "running" | "success" | "failed" | "canceled"
  /** The instant a list shows for the task: when it ended, else when it was created. */
  timeAt: string
  summary: string
  createdAt: string
  /** Set when the task was started from an agent. */
  agentId?: string
  /** Set when the task was started from an issue. */
  issueId?: string
  /** The latest run ended on questions the user answers by continuing it. */
  awaitingAnswer?: boolean
  /** The run behind the current status. */
  lastRunId?: string
  /** Why the latest run failed: the server's text, class, and cause. */
  errorMessage?: string
  failureClass?: import("./api/types").ApiFailureClass
  failureCause?: import("./api/types").ApiFailureCause
  /** What the task serves, named; see taskLabel. */
  origin?: import("./api/types").ApiTaskOrigin
}

/** Tier 1 conversation (user-facing dialogue). */
export interface Conversation {
  id: string
  channel: string
  title: string
  createdAt: string
}

// --- Route types ---

// Every Space-owned route carries the Space's public id: the URL is
// authoritative for Space context, never a previously-selected Space held in
// local state. `artifact` is the one ID-resolved exception (see
// docs/design/portal-navigation-and-space-context.md) -- Portal looks it up
// by id alone and then reconciles the shell to the artifact's own Space.
export type Route =
  | { name: "login" }
  // Folds the former home/conversations/conversation routes: the composer
  // and its list live at the collection form, one open conversation at the
  // detail form.
  | { name: "chat"; spaceId: string; conversationId?: string }
  | { name: "task"; spaceId: string; taskId: string }
  /** folder is the open folder's id; absent means the root. */
  | { name: "explore"; spaceId: string; folder?: string }
  | { name: "agents"; spaceId: string }
  | { name: "agent"; spaceId: string; agentId: string }
  | {
      name: "account"
      section?: "general" | "usage" | "webhook" | "chat" | "invitations" | "sessions"
      // A chat bot's link code, carried in the address the bot sends so the
      // Chat accounts section opens on its confirmation. Only for "chat".
      code?: string
    }
  | {
      name: "space"
      spaceId: string
      section?:
        | "overview"
        | "members"
        | "plugins"
        | "security"
        | "secrets"
        | "serviceAccounts"
        | "assistants"
        | "audit"
        | "memberNew"
      // The open Space Assistant. Only meaningful for the assistants section.
      assistantId?: string
    }
  | {
      name: "admin"
      section?:
        | "overview"
        | "administrators"
        | "accounts"
        | "spaces"
        | "models"
        | "calls"
        | "plugins"
        | "audit"
      // The account whose detail is open, so the panel survives a reload and can
      // be linked. Only meaningful for the accounts section.
      userId?: string
      // The Space whose metadata detail is open, so Overview can link a Space
      // needing attention to it. Only meaningful for the spaces section.
      spaceId?: string
    }
  | { name: "workflows"; spaceId: string }
  // The full-page editor a new Workflow is authored in before it exists.
  | { name: "workflowNew"; spaceId: string }
  | { name: "workflow"; spaceId: string; workflowId: string }
  | { name: "workflowRun"; spaceId: string; workflowRunId: string }
  | { name: "schedules"; spaceId: string }
  | ({ name: "issues"; spaceId: string } & IssueCollectionQuery)
  | { name: "issue"; spaceId: string; issueId: string }
  | { name: "artifacts"; spaceId: string }
  | { name: "artifact"; artifactId: string }
  | { name: "marketplace" }
  // The page a person lands on: what waits on them in every Space they belong
  // to, so it carries no Space of its own. Its address is the bare `#/`.
  | { name: "needsMe" }
  // Remote Control is account-scoped, not Space-scoped: a live local session
  // belongs to a user's machine, which has no Space. So these are global routes,
  // like Account. See docs/design/remote-control.md.
  | { name: "remoteControl" }
  | { name: "remoteControlSession"; sessionId: string }
  | { name: "help"; slug?: string }
  // Confirming a CLI or Desktop sign-in. Account-scoped and rendered before the
  // Space gate, so an account with no usable Space can still confirm. `code` is
  // the one the client's link carries; without it the page asks for one.
  | { name: "signIn"; code?: string }
  // An unrecognized hash, or a route name AppRouter has no case for -- never
  // silently falls through to Chat (docs/design/portal-navigation-and-space-context.md).
  | { name: "notFound" }

/** Every `Route["name"]` that carries a `spaceId` -- i.e. every Space-owned route. */
export type SpaceScopedRouteName = Extract<Route, { spaceId: string }>["name"]

/** One breadcrumb segment: a label and the route it links to. */
export interface BreadcrumbCrumb {
  label: string
  route: Route
}

// --- Agent (user-owned persona) ---

export interface Agent {
  id: string
  name: string
  description?: string
  instructions?: string
  model?: string
  plugins?: string[]
  sandboxNetworkTier?: string
  sandboxFilesystemTier?: string
  secretConsumption?: import("./api/types").ApiSecretConsumption
  /** Grants a run started now would not be given, for every role. */
  secretGrantProblems?: import("./api/types").ApiSecretGrantProblem[]
  revision: number
  createdAt: string
}

export interface AgentRevision {
  id: string
  agentId: string
  revision: number
  name: string
  description: string
  instructions: string
  model?: string
  createdBy: string
  createdAt: string
}

/**
 * The Issue collection's projection, carried in the URL so a reload or a
 * copied link reproduces it. Navigation state, not a saved view. Every field
 * absent is the default List over the whole collection.
 */
export interface IssueCollectionQuery {
  view?: "board"
  /** "me", or a member's user id. */
  owner?: string
  /** `agent:<id>` or `workflow:<id>`, the same encoding the Issue editor uses. */
  executor?: string
}

export interface Issue {
  id: string
  userId: string
  parentIssueId?: string | null
  title: string
  description: string
  status: "todo" | "in_progress" | "done"
  /** The accountable person for this Issue, independent of who or what
   *  executes it. */
  ownerId?: string | null
  /** What is selected to perform the work -- an Agent or a Workflow, never a
   *  person. Both null means no executor is selected. */
  executorKind?: "agent" | "workflow" | null
  executorId?: string | null
  createdBy: string
  createdAt: string
  updatedAt: string
  /** Optimistic-concurrency token; an update must send the version it read. */
  version: number
  /** Derived server-side per response, never stored. */
  childCount: number
  doneChildCount: number
  commentCount: number
  /** Set when a Space Assistant escalated this Issue from a chat. */
  escalation?: IssueEscalation
}

/** Where an escalated Issue came from; members answer the requester from it. */
export interface IssueEscalation {
  conversationId: string
  assistantId: string
  /** The person who asked, a BuildMax user id. */
  requestedBy: string
}

export interface Workflow {
  id: string
  spaceId: string
  name: string
  description: string
  definition: string
  status: "draft" | "published" | "archived"
  revision: number
  createdBy: string
  createdAt: string
  updatedAt: string
}

export interface WorkflowRevision {
  id: string
  workflowId: string
  revision: number
  name: string
  description: string
  definition: string
  status: string
  createdBy: string
  createdAt: string
}

export interface WorkflowRun {
  id: string
  workflowId: string
  workflowRevision?: number | null
  issueId?: string | null
  status: "pending" | "running" | "failing" | "canceling" | "succeeded" | "failed" | "canceled"
  createdBy: string
  createdAt: string
  startedAt?: string | null
  endedAt?: string | null
  errorMessage?: string | null
  /** When the run fails if unfinished; null when its definition sets no timeout. */
  deadlineAt?: string | null
  result?: unknown | null
}

export interface WorkflowNodeRun {
  id: string
  workflowRunId: string
  nodeId: string
  nodeIndex: number
  nodeType: string
  needs?: string[] | null
  issueAccess?: string | null
  targetAgentId?: string | null
  agentRevision?: number | null
  agentName?: string | null
  agentDescription?: string | null
  agentInstructions?: string | null
  prompt: string
  status: "pending" | "running" | "retry_wait" | "waiting" | "succeeded" | "failed" | "canceled" | "blocked"
  /** Attempts admitted so far (0 before dispatch) and the node's budget. */
  attempt: number
  maxAttempts: number
  timeoutSeconds?: number | null
  /** When the current attempt times out, and when a retry_wait node retries. */
  deadlineAt?: string | null
  nextAttemptAt?: string | null
  taskId?: string | null
  taskRunId?: string | null
  resolvedInput?: string | null
  output?: string | null
  errorMessage?: string | null
  createdAt: string
  startedAt?: string | null
  endedAt?: string | null
}

/** A durable request a workflow run waits on: a human_input step's question
 *  (kind "input") or questions a step's Agent asked (kind "question"). */
export interface WorkflowRequest {
  id: string
  workflowRunId: string
  /** The Workflow whose run asks. */
  workflowId: string
  nodeRunId: string
  nodeId: string
  kind: string
  prompt: string
  questions: Question[]
  /** The JSON Schema an answer must satisfy; null means free text. */
  responseSchema: unknown | null
  status: "pending" | "answered" | "declined" | "expired" | "canceled" | string
  expiresAt?: string | null
  response?: unknown
  respondedBy?: string | null
  respondedAt?: string | null
  createdAt: string
}

/**
 * One run of an Issue. An Agent run carries its Task and the Agent's final
 * answer (null until it has one; a Task's summary falls back to its input,
 * which is not something the run produced). A Workflow run carries its steps.
 */
export type IssueRun =
  | { kind: "agent"; task: Task; output: string | null }
  | { kind: "workflow"; run: WorkflowRun; steps: WorkflowNodeRun[] }

export interface OutputSource {
  sourceType: string
  taskId?: string
  taskRunId?: string
  conversationId?: string
  workflowRunId?: string | null
  workflowNodeRunId?: string | null
  workflowNodeId?: string | null
}

export interface IssueOutput {
  id: string
  title: string
  kind: string
  /** The artifact's whole address, no run needed. */
  artifactId: string
  filename?: string
  mediaType?: string
  sizeBytes?: number
  source: OutputSource
  createdAt: string
}

export interface IssueFlow {
  issue: Issue
  /** Set on a sub-issue; children is set on a parent. Never both. */
  parent: Issue | null
  children: Issue[]
  workflow?: Workflow | null
  /** Agent runs and Workflow runs as one list, newest first: runs[0] is the latest. */
  runs: IssueRun[]
  outputs: IssueOutput[]
  /** How many runs the Issue has, counting the same list. */
  total: number
}

// --- Explore (user file structure) ---

export type ExploreNode =
  | { id: string; name: string; type: "folder"; children: ExploreNode[] }
  | { id: string; name: string; type: "file"; content?: string }
