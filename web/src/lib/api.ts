// Typed client for the ansible-ui control-plane API.

export type RunStatus = "awaiting" | "queued" | "pending" | "running" | "success" | "failed" | "canceled";

export type AppId =
  | "ansible"
  | "terraform"
  | "tofu"
  | "terragrunt"
  | "pulumi"
  | "bash"
  | "powershell"
  | "python";

export type DirectoryRule = {group: string; role: string};
export type GrantRow = {id:string; username:string; local:string; mapped:string; proposed:string; matches:string[]; conflict:boolean; effective:{source:string;role:string;caps:string[] | null}};
export type ChangeWindow = {name:string; start:string; end:string; hosts:string[] | null};
export type CalendarPolicy = {zone:string; enforce:boolean; excluded:string[]; windows:ChangeWindow[]};
export interface Project {
  visibility?: "private" | "internal" | "open";
  reviewAccess?: boolean;
  capabilities?: string[];
  id: string;
  slug: string;
  name: string;
  description: string;
  path: string;
  sourceType: string;
  gitUrl?: string;
  gitBranch?: string;
  repositoryId?: string | null;
  subPath?: string;
  createdAt: string;
  updatedAt: string;
  playbooks?: string[];
  inventoryFiles?: string[];
  repositoryName?: string;
  myRole?: ProjectRole;
}

export interface LoginDevice {
  id: string;
  kind: "browser" | "session";
  device: string;
  peer: string;
  current: boolean;
  created: string;
  expires: string;
  lastLogin?: string;
}

export interface User {
  displayName?: string;
  suspended?: boolean;
  mustChange?: boolean;
  external?: boolean;
  lastLogin?: string;
  lastProvider?: string;
  revision?: number;
  id: string;
  username: string;
  email: string;
  role: string;
  twoFactorEnabled?: boolean;
  emailOtpEnabled?: boolean;
  createdAt: string;
}

export interface GroupRule {
  group: string;
  role: string;
}
export interface AuthMapping {
  rules: GroupRule[];
  ldapGroupAttr: string;
  oidcGroupsClaim: string;
  ldapDebug?: boolean;
  oidcRequiredClaim?: string;
  oidcAutoLogin?: boolean;
}

export interface SMTPConfig {
  host: string;
  port: string;
  from: string;
  username: string;
  password: string;
}

export interface GalaxyReport {
  name: string; url: string; kind: string; auth: string; checked: number; available: boolean;
  count: number; error?: string; syncState?: string; origin?: string; fallbackAt?: number; stale?: boolean; lastSync?: number;
  collections?: {namespace:string; name:string; highest_version:{version:string}}[];
}
export interface GalaxyConfig {
  servers?: GalaxyReport[];
  tokenSet?: boolean;
  keepToken?: boolean;
  policy?: {server?:string;sources?:Record<string,string>;mode:string;projects:Record<string,string>|null;schedules?:Record<string,string>};
  serverUrl: string;
  token: string;
  cliArgs: string;
}

export type ProjectRole = "viewer" | "editor" | "admin";
export interface ProjectMember {
  projectId: string;
  userId: string;
  username: string;
  email?: string;
  role: ProjectRole;
  createdAt: string;
}

export interface Credential {
  id: string;
  name: string;
  type: "ssh" | "login_password" | "vault" | "gcp" | "azure";
  login?: string;
  hasSecret: boolean;
  sshCertificate?: string;
  ownerUserId?: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface Repository {
  id: string;
  name: string;
  gitUrl: string;
  branch: string;
  credentialId?: string | null;
  status: "unknown" | "syncing" | "ready" | "error";
  lastCommit?: string;
  lastError?: string;
  lastSyncedAt?: string | null;
  cacheEnabled?: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface AuthStatus {
  pendingFactor?: { method: "totp" | "email" | "setup"; trustDays?: string; secret?: string; qrDataUri?: string } | null;
  require2FA?: boolean;
  needsSetup: boolean;
  authenticated: boolean;
  user: User | null;
  providers?: { local: boolean; ldap: boolean; oidc: boolean; saml?: boolean; github?: boolean; bitbucket?: boolean };
  oidcAutoLogin?: boolean;
  docsEnabled?: boolean;
}

export interface ParamDoc {
  name: string;
  in: string;
  desc: string;
}

export interface EndpointDoc {
  method: string;
  path: string;
  group: string;
  summary: string;
  auth: boolean;
  admin: boolean;
  params?: ParamDoc[];
  request?: string;
  response?: string;
}

export interface ApiModelField {
  name: string;
  type: string;
}
export interface ApiModelDoc {
  name: string;
  description: string;
  fields: ApiModelField[];
}
export interface ApiDocs {
  enabled: boolean;
  baseUrl: string;
  authNote: string;
  endpoints: EndpointDoc[];
  models?: ApiModelDoc[];
}

export type ServiceInput = { name:string; ownerId:string; purpose:string; projectId:string; allowRun:boolean };
export type ServiceAccount = ServiceInput & {id:string; owner:string};
export type TokenInput = {name:string; projectId:string; expiresDays:number; allowRun:boolean};
function tokensPath(service?:string) {
  return service ? "/api/services/"+service+"/tokens" : "/api/tokens";
}
export interface APIToken {
  projectId?: string;
  serviceId?: string;
  allowRun?: boolean;
  rotatedAt?: string;
  id: string;
  userId: string;
  name: string;
  prefix: string;
  lastUsedAt?: string | null;
  expiresAt?: string | null;
  createdAt: string;
  token?: string; // present only on creation
}

export interface SurveyVar {
  name: string;
  title: string;
  type: "text" | "int" | "enum" | "secret";
  required: boolean;
  default?: string;
  description?: string;
  options?: string[];
}

export interface EnvSecret {
  name: string;
  type: "env" | "var";
  value?: string; // write-only
  hasValue?: boolean; // read-only
}

export interface ExternalSecretRef {
  name: string;
  backend: string;
  path: string;
  field?: string;
  asVar?: boolean;
}

export interface Environment {
  id: string;
  name: string;
  description: string;
  extraVars: Record<string, unknown>;
  envVars: Record<string, string>;
  secrets: EnvSecret[];
  externalSecrets?: ExternalSecretRef[];
  createdAt: string;
  updatedAt: string;
}

export interface SecretBackend {
  id: string;
  name: string;
  type: "vault" | "aws" | "azure" | "gcp" | "cyberark";
  address: string;
  mount?: string;
  namespace?: string;
  insecure?: boolean;
  region?: string; // aws
  tenantId?: string; // azure
  accessKeyId?: string; // aws key id / azure client id / gcp project id
  token?: string; // write-only secret credential
  hasToken?: boolean; // read-only
  createdAt: string;
  updatedAt: string;
}

export interface Schedule {
  timezone?: string;
  overlap?: string;
  blockedBy?: string;
  skippedAt?: string;
  id: string;
  templateId: string;
  workflowId?: string;
  name: string;
  cron: string;
  once: boolean;
  active: boolean;
  lastRunAt?: string | null;
  nextRunAt?: string | null;
  createdAt: string;
  updatedAt: string;
  templateName?: string;
  projectId?: string;
}

export type IntegrationAuth = "none" | "token" | "hmac" | "github" | "bitbucket" | "basic";

export interface Integration {
  id: string;
  templateId: string;
  workflowId?: string;
  name: string;
  token: string;
  active: boolean;
  authMethod: IntegrationAuth;
  authHeader?: string;
  passPayload: boolean;
  aliases?: string[];
  hasSecret: boolean;
  authSecret?: string; // write-only
  lastTriggeredAt?: string | null;
  createdAt: string;
  templateName?: string;
  projectId?: string;
}

export interface Policy { sessionHours: number; trustDays: number; attempts: number }
export interface Finding { id: string; name: string; date?: string }
export interface Overview {
  findings: { active: number; unknown: number } & Record<"missing" | "stale" | "open" | "tokens", Finding[] | null>;
  policy: Policy;
}

export interface Activity {
  result?: string;
  correlationId?: string;
  projectId?: string;
  id: string;
  actor: string;
  action: string;
  target: string;
  detail: string;
  createdAt: string;
}

export interface Application {
  id: string;
  name: string;
  icon: string;
  bin: string;
  args: string[];
  priority: number;
  active: boolean;
  kind: "builtin" | "custom";
  createdAt: string;
  updatedAt: string;
}

export type NotifyType =
  | "telegram" | "slack" | "webhook" | "email"
  | "discord" | "teams" | "gotify" | "rocketchat" | "ntfy" | "googlechat" | "pushover" | "dingtalk" | "pagerduty" | "opsgenie";

export interface NotificationChannel {
  id: string;
  type: NotifyType;
  name: string;
  enabled: boolean;
  events: string[];
  config: Record<string, string>;
  projectId?: string | null;
  template?: string;
  createdAt: string;
  updatedAt: string;
}

export interface NotificationLog {
  id: string;
  channelId: string;
  channelName: string;
  channelType: NotifyType | string;
  runId: string;
  runName: string;
  projectId: string;
  event: string;
  ok: boolean;
  error?: string;
  createdAt: string;
}

export interface HostFacts {
  host: string;
  inventoryId?: string;
  facts?: Record<string, unknown>;
  gatheredAt: string;
  os?: string;
  distro?: string;
  ip?: string;
  kernel?: string;
}

export interface HostMonitor {
  host: string;
  inventoryId: string;
  status: "up" | "down" | "unknown";
  consecFails: number;
  threshold: number;
  lastError?: string;
  lastCheckedAt?: string | null;
  lastUpAt?: string | null;
  createdAt: string;
}

export type ProjectCap = "view" | "run" | "edit" | "manage";
export interface CustomRole {
  id: string;
  name: string;
  description?: string;
  permissions: ProjectCap[];
  createdAt: string;
  updatedAt: string;
}

export interface SecretAccessLog {
  id: string;
  actor: string;
  action: string; // run-secrets | pubkey | credential-use
  credentialId?: string;
  credentialName?: string;
  detail?: string;
  createdAt: string;
}

export type InventoryChange = { name: string; before: string[] | null; after: string[] | null };
export type InventoryDiff = { added: string[]; removed: string[]; changed: InventoryChange[]; groups: InventoryChange[] };
export type InventoryHistory = {
  status: string;
  checked?: string;
  versions: { id: string; at: string; total: number }[];
};
export interface InventoryHosts {
  state?: string;
  groups: { name: string; hosts: string[]; children?: string[] }[];
  hosts: string[];
  total: number;
  unsupported?: boolean;
  message?: string;
}

export type InventoryType = "static" | "file" | "dynamic" | "cloud";

export interface Inventory {
  id: string;
  projectId: string;
  name: string;
  type: InventoryType;
  content: string;
  provider?: string; // cloud: aws_ec2 (…)
  credentialId?: string | null; // cloud
  region?: string; // cloud
  runnerTag?: string; // affinity: pin runs using this inventory to a runner with this tag
  connCredentialIds?: string[]; // non-cloud: SSH credentials used to connect to the hosts
  createdAt: string;
  updatedAt: string;
}

export interface Template {
  id: string;
  projectId: string;
  name: string;
  description: string;
  app: AppId;
  action?: string;
  playbook: string;
  inventoryId?: string | null;
  inventoryIds?: string[];
  maxConcurrent?: number;
  vaultCredentialId?: string | null;
  environmentId?: string | null;
  surveyVars: SurveyVar[];
  limit: string;
  tags: string;
  skipTags: string;
  extraVars: Record<string, unknown>;
  check: boolean;
  diff: boolean;
  verbosity: number;
  cliArgs?: string[];
  prompts?: TemplatePrompts;
  allowParallel?: boolean;
  autorunOnCommit?: boolean;
  suppressSuccessNotifications?: boolean;
  suppressAllNotifications?: boolean;
  workspace?: string;
  autoApprove?: boolean;
  vaults?: string[];
  type?: "task" | "build" | "deploy";
  buildTemplateId?: string | null;
  runnerTag?: string;
  requiresApproval?: boolean;
  artifactPaths?: string[];
  tfBackend?: string;
  lastBuildVersion?: string;
  projectName?: string; // hydrated by /api/templates/all for the cross-project workflow picker
  createdAt: string;
  updatedAt: string;
}

export interface Incident {
  id:string; projectId:string; project:string; name:string; origin:string;
  state:"open"|"acknowledged"|"resolved"|"recovered"; count:number;
  latest:string; previous:string; recovery:string; first:string; last:string;
  closed?:string; owner:string; note:string; reason:string; revision:number;
  verified:boolean; runs:string[]; canManage:boolean;
}
export interface Runner {
  draining?: boolean;
  active?: number;
  health?: { ansible:string;freeBytes:number;capabilities?:string[];prepared:number;prepMs:number;hits:number;misses:number;bypass:number;cacheBytes?:number;offlineUses?:number;galaxyFailures?:number;galaxyRetries?:number;galaxyPolicy?:boolean };
  id: string;
  name: string;
  url: string;
  tags: string[];
  platform?: string;
  version?: string;
  maxConcurrent?: number;
  builtin: boolean;
  status: "online" | "offline";
  lastSeenAt?: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface TemplatePrompts {
  independent?: boolean;
  cliArgs?: boolean;
  branch?: boolean;
  inventory?: boolean;
  limit?: boolean;
  tags?: boolean;
  skipTags?: boolean;
  debug?: boolean;
  vaults?: boolean;
}

export interface TemplateView {
  id: string;
  name: string;
  app: string;
  search: string;
  position: number;
  createdAt: string;
  updatedAt: string;
}

export interface RunStats {
  hosts: number;
  ok: number;
  changed: number;
  unreachable: number;
  failed: number;
  skipped: number;
  rescued: number;
  ignored: number;
}

export interface Run {
  queueReason?: string;
  workflowRunId?:string;
  source?: { staged?:boolean; approval?: {plan?:string; requesterId:string; requester:string; reviewer?:string; reason:string; reference?:string; count:number; expires:string}; inventoryId: string; templateId: string; branch?: string; runnerTag?: string };
  id: string;
  projectId: string;
  templateId?: string | null;
  environmentId?: string | null;
  name: string;
  triggeredBy?: string;
  app: AppId;
  action?: string;
  commit?: string;
  inventoryName?: string;
  version?: string;
  runnerId?: string;
  runnerName?: string;
  playbook: string;
  status: RunStatus;
  exitCode?: number | null;
  limit: string;
  tags: string;
  skipTags: string;
  extraVars: Record<string, unknown>;
  check: boolean;
  diff: boolean;
  verbosity: number;
  cliArgs?: string[];
  workspace?: string;
  artifactPaths?: string[];
  autoApprove?: boolean;
  args: string[];
  stats: RunStats;
  createdAt: string;
  startedAt?: string | null;
  finishedAt?: string | null;
  projectName?: string;
}

export interface DashboardStats {
  projects: number;
  templates: number;
  runsTotal: number;
  runsByState: Record<string, number>;
  active: number;
  recentRuns: Run[] | null;
}

export interface FileNode {
  name: string;
  path: string;
  type: "dir" | "file";
  size?: number;
  children?: FileNode[];
}

export interface RunnerCapacity {
  id: string;
  name: string;
  online: boolean;
  builtin: boolean;
  tags: string[];
  active: number;
  maxConcurrent: number;
}

export interface ClusterInfo {
  leader: boolean;
  runners: RunnerCapacity[];
  queued: Run[];
  running: Run[];
  counts: { queued: number; running: number; awaiting: number; runnersOnline: number };
}

export interface SyslogConfig {
  enabled: boolean;
  address: string;
  protocol: string; // udp | tcp
  tag: string;
  httpEnabled: boolean;
  httpUrl: string;
  httpToken: string;
  httpFormat: string; // splunk | elasticsearch | generic
}

export type RecoveryResult = {
  kind:"backup"|"checksum"|"restore"; version:string; outcome:"passed"|"failed"; observedAt:string;
};
export interface Preflight {
  storage?:{fresh:number; observedAt:number; backupAgeSeconds:number|null; unknown:string[];
    filesystems:{id:string;roles:string[];freeBytes:number;totalBytes:number;freeInodes:number;totalInodes:number;low:number}[]};
  asOf:string; apiVersion:string; dataFreeBytes:number|null;
  work:{active:number;queued:number;awaiting:number;workflows:number;pausedPlans:number;paused:boolean|null}|null;
  runners:{name:string;online:boolean;version:string;compatibility:string;freeBytes:number|null}[]|null;
  schedules:{name:string;next:string|null}[]|null;
  checks:(RecoveryResult & {actor:string; recordedAt:string})[]|null;
}
export interface SystemInfo {
  system: { version: string; goVersion: string; platform: string };
  ansible?: string;
  database: { dialect: string };
  auth: Record<string, boolean>;
  notifications: { type: string; configured: boolean }[];
  cluster: { highAvailability: boolean };
  runners: { remoteRunners: boolean; total: number; online: number };
  taskSettings: { maxDurationSec: number };
  featureFlags: Record<string, boolean>;
}

export type WorkflowCondition = "always" | "on_success" | "on_failure";

export interface WorkflowStep {
  name: string;
  templateId: string;
  condition: WorkflowCondition;
  when?: string;
  inventoryId?: string;
  environmentId?: string;
  vaultCredentialId?: string;
  parallel?: boolean;
}

export interface Workflow {
  id: string;
  projectId: string;
  name: string;
  description: string;
  steps: WorkflowStep[];
  variables?: Record<string, string>;
  createdAt: string;
  updatedAt: string;
}

export interface WorkflowVersion {
  id: string;
  workflowId: string;
  version: number;
  name: string;
  description: string;
  steps: WorkflowStep[];
  variables?: Record<string, string>;
  actor?: string;
  createdAt: string;
}

export interface StagePreview {
  recovery?:Record<string,string>;
  inventoryName:string; limit:string; independent:boolean;
  requestId: string;
  fingerprint: string;
  hosts: string[];
  revision?: string;
}
export interface WorkflowRunStep {
  batch?: { phase?:string;port?:number;recoveryId?:string; hosts:string[]; deadline:string; completed?:string[]; failed?:string[]; skipped?:string[] };
  name: string;
  templateId: string;
  condition: WorkflowCondition;
  when?: string;
  inventoryId?: string;
  environmentId?: string;
  vaultCredentialId?: string;
  parallel?: boolean;
  runId?: string;
  status: string; // pending | running | success | failed | skipped
}

export interface WorkflowRun {
  id: string;
  workflowId: string;
  projectId: string;
  name: string;
  triggeredBy?: string;
  status: string; // running | success | failed | canceled
  steps: WorkflowRunStep[];
  createdAt: string;
  startedAt?: string;
  finishedAt?: string;
  workflowName?: string;
  projectName?: string;
}

export interface DayBucket {
  date: string;
  success: number;
  failed: number;
  other: number;
  total: number;
}

export interface TemplateInsight {
  templateId: string;
  templateName: string;
  runs: number;
  successRate: number;
  avgDurationSec: number;
}
export interface Insights {
  days: number;
  perDay: DayBucket[];
  total: number;
  successRate: number;
  avgDurationSec: number;
  avgWaitSec: number;
  byTemplate: TemplateInsight[];
}

export interface RunArtifact {
  id: string;
  runId: string;
  name: string;
  size: number;
  createdAt: string;
}

export interface PushedBranch {
  id: string;
  projectId: string;
  branch: string;
  commit: string;
  prUrl?: string;
  files: string[];
  actor: string;
  createdAt: string;
}

export interface RequirementItem {
  kind: "collection" | "role";
  name: string;
  version?: string;
  source: "galaxy" | "git" | "local";
  url?: string; // external link (galaxy/git)
  path?: string; // project-relative file to open in the editor
}

export interface Requirements {
  files: string[];
  items: RequirementItem[];
}

/** The browser's IANA timezone, sent with every run so timestamps are local. */
export function browserTimezone(): string {
  try {
    return localStorage.getItem("aui.tz") || Intl.DateTimeFormat().resolvedOptions().timeZone || "";
  } catch {
    return "";
  }
}

export interface TargetPreview {
  dynamic?: boolean; baseline?: string; previousCount?: number; added?: string[];
  inventory: string; inventoryId: string; playbook: string; limit: string;
  hosts: string[] | null; approval: boolean; independent?: boolean; ansible: boolean; retry: boolean;
  canRetry: boolean; failed: number; unreachable: number; fingerprint: string;
}

export interface LaunchRequest {
  workspace?: string;
  runnerTag?: string;
  review?: { offlineGalaxy?:boolean; refreshGalaxy?: boolean; from?: string; retry: boolean; unreachable: boolean; confirm?: string; acceptUnknown?: boolean };
  projectId: string;
  app?: AppId;
  action?: string;
  timezone?: string;
  playbook: string;
  inventoryId?: string;
  name?: string;
  limit?: string;
  tags?: string;
  skipTags?: string;
  extraVars?: Record<string, unknown>;
  check?: boolean;
  diff?: boolean;
  verbosity?: number;
  cliArgs?: string[];
  branch?: string;
  vaultCredentialId?: string;
  vaults?: string[];
  environmentId?: string;
}

/** The active project id (multi-tenant scope), sent with every request. */
export function currentProjectId(): string {
  try {
    return localStorage.getItem("aui.project") || "";
  } catch {
    return "";
  }
}

export type Verification = (done: (success: boolean) => void) => void;
export const protection: { verify?: Verification } = {};

async function http<T>(method: string, path: string, body?: unknown, retry = true, allProjects = false): Promise<T> {
  const headers: Record<string, string> = {};
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const proj = currentProjectId();
  if (proj && !allProjects) headers["X-Project-Id"] = proj;
  const res = await fetch(path, {
    method,
    credentials: "same-origin",
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (res.status === 428 && retry && protection.verify) {
    const ok = await new Promise<boolean>(protection.verify);
    if (!ok) throw new Error("Verification cancelled");
    return http<T>(method, path, body, false, allProjects);
  }
  if (res.status === 401 && !path.startsWith("/api/auth/")) {
    window.dispatchEvent(new Event("auth:unauthorized"));
  }
  if (!res.ok) {
    let message = `${res.status} ${res.statusText}`;
    try {
      const data = await res.json();
      if (data?.error) message = data.error;
    } catch {
      /* non-json error body */
    }
    throw new Error(message);
  }
  if (res.status === 204) return undefined as T;
  const ct = res.headers.get("content-type") || "";
  if (ct.includes("application/json")) return res.json() as Promise<T>;
  return (await res.text()) as unknown as T;
}

export type MonitorConfig = {
 mode: "off" | "stdout" | "syslog";
 groups: string[];
 zabbix: boolean;
 disablePrometheus: boolean;
};
export type MonitoringState = {
 config: MonitorConfig;
 tokenSet: boolean;
 denied: number;
 prometheus: number;
 zabbix: number;
 attempt: number;
 written: number;
 failed: number;
 syslog: number;
 snapshot: {
   database: number; online: number; queue: number; queueAge: number;
   failedHour: number; overdue: number; deliveryFailures: number;
   runners: {id:string; name:string; online:number; load:number; capacity:number}[];
 };
};

export type DailyTask = {number:number;line:number};
export type MembershipEvent = {id:string;projectId:string;project:string;inventoryId:string;inventory:string;at:string;groups:string[];before:string[]|null;baseline:boolean;gap:boolean};
export type Observation = {incident?:string;id:string;projectId:string;project:string;inventory:string;inventoryId:string;host:string;at:string;ok:number;changed:number;failed:number;skipped:number;unreachable:number;line:number;failure?:DailyTask};
export type ComparedRun = {id:string;at:string;status:string;revision:string;inventory:string;inventoryId:string;limit:string;duration:number|null;changes:DailyTask[]|null};
export const api = {
  incidents: (closed:boolean,offset:number,incident="") => http<{items:Incident[];more:boolean}>("GET",`/api/incidents?closed=${closed}&offset=${offset}&incident=${encodeURIComponent(incident)}`),
  changeIncident:(id:string,body:{projectId:string;revision:number;action:"resolve"|"acknowledge";owner:string;note:string})=>http<void>("PUT","/api/incidents/"+id,body),
  shortcuts: () => http<{id:string;project:string;pinned:boolean;recent?:string}[]>("GET","/api/daily/templates"),
  pinTask: (id:string,pinned:boolean) => http("PUT","/api/daily/templates/"+id,{pinned}),
  shortcutTemplates: () => http<Template[]>("GET","/api/templates",undefined,true,true),
  hostHistory: (host:string,offset:number,projectId:string,inventoryId:string) => http<{membership:MembershipEvent[];items:Observation[];more:boolean;pruned:boolean;gaps:number;truncated:boolean;retentionDays:number}>("GET","/api/daily/hosts?"+new URLSearchParams({host,projectId,inventoryId,offset:String(offset)})),
  comparisonOptions: (id:string) => http<{id:string;at:string;status:string}[]>("GET","/api/runs/"+id+"/comparison"),
  compareRuns: (id:string,other:string) => http<ComparedRun[]>("GET","/api/runs/"+id+"/comparison?other="+encodeURIComponent(other)),
  monitoring: () => http<MonitoringState>("GET", "/api/settings/monitoring"),
  saveMonitoring: (config: MonitorConfig) => http<MonitoringState>("PUT", "/api/settings/monitoring", config),
  testMonitoring: (kind: string) => http<MonitoringState>("POST", "/api/settings/monitoring/test", {kind}),
  stats: () => http<DashboardStats>("GET", "/api/stats"),

  // auth
  saveProfile: (displayName:string) => http<{displayName:string}>("PUT","/api/auth/profile",{displayName}),
  authStatus: () => http<AuthStatus>("GET", "/api/auth/status"),
  me: () => http<User>("GET", "/api/auth/me"),
  login: (username: string, password: string) =>
    http<User | { twoFactorRequired: true }>("POST", "/api/auth/login", { username, password }),
  verifyLogin: (code: string, remember: boolean) => http<User>("POST", "/api/auth/verify", { code, remember }),
  cancelLogin: () => http<void>("POST", "/api/auth/verify", { cancel: true }),
  loginDevices: () => http<LoginDevice[]>("GET", "/api/auth/2fa/devices"),
  revokeDevice: (device: LoginDevice) => http<void>("DELETE", `/api/auth/2fa/${device.kind}s/${device.id}`),
  forgetUserBrowsers: (id: string) => http<void>("POST", `/api/users/${id}/2fa/forget`, {}),
  forgetBrowsers: () => http<void>("POST", "/api/auth/2fa/forget", {}),
  setFactorPolicy: (required: boolean) => http<{ required: boolean }>("PUT", "/api/settings/2fa", { required }),
  logout: () => http<{ ok: boolean }>("POST", "/api/auth/logout", {}),
  startFactorChange: (code: string) => http<{ secret: string; otpauthUrl: string; qrDataUri?: string }>("POST", "/api/auth/2fa/change", { action: "start", code }),
  endFactorChange: (action: "cancel" | "confirm", code?: string) => http<void>("POST", "/api/auth/2fa/change", { action, code }),
  twoFactorSetup: () => http<{ secret: string; otpauthUrl: string; qrDataUri?: string }>("POST", "/api/auth/2fa/setup", {}),
  twoFactorEnable: (code: string) => http<{ enabled: boolean }>("POST", "/api/auth/2fa/enable", { code }),
  twoFactorDisable: (code: string) => http<{ enabled: boolean }>("POST", "/api/auth/2fa/disable", { code }),
  resetUser2FA: (id: string) => http<{ enabled: boolean }>("POST", `/api/users/${id}/2fa/reset`, {}),
  enableEmailOTP: () => http<{ emailOtpEnabled: boolean }>("POST", "/api/auth/2fa/email/enable", {}),
  disableEmailOTP: () => http<{ emailOtpEnabled: boolean }>("POST", "/api/auth/2fa/email/disable", {}),
  getSMTP: () => http<SMTPConfig>("GET", "/api/settings/smtp"),
  setSMTP: (b: SMTPConfig) => http<SMTPConfig>("PUT", "/api/settings/smtp", b),
  galaxyTask: (projectId:string,action:string,runnerTag:string) => http<{id:string}>("POST","/api/settings/galaxy/tasks",{projectId,action,runnerTag}),
  testGalaxy: (name:string) => http<GalaxyReport>("POST","/api/settings/galaxy/test",{name}),
  getGalaxy: () => http<GalaxyConfig>("GET", "/api/settings/galaxy"),
  setGalaxy: (b: GalaxyConfig) => http<GalaxyConfig>("PUT", "/api/settings/galaxy", b),
  getNotifyProxy: () => http<{ proxyUrl: string }>("GET", "/api/settings/notify-proxy"),
  setNotifyProxy: (proxyUrl: string) => http<{ proxyUrl: string }>("PUT", "/api/settings/notify-proxy", { proxyUrl }),
  getAuthMapping: () => http<AuthMapping>("GET", "/api/settings/auth-mapping"),
  setAuthMapping: (b: AuthMapping) => http<AuthMapping>("PUT", "/api/settings/auth-mapping", b),
  setup: (b: { username: string; email?: string; password: string }) =>
    http<User | { twoFactorRequired: true }>("POST", "/api/auth/setup", b),
  changePassword: (current: string, next: string) => http<void>("POST", "/api/auth/password", { current, next }),
  account: (id: string) => http<{
    projects: { id: string; name: string; role: string }[];
    events: { action: string; at: string }[];
    tokens: APIToken[] | null;
  }>("GET", "/api/users/" + id),
  editAccount: (id: string, changes: { revision?: number; email?: string; role?: string; suspended?: boolean; reset?: boolean }) =>
    http<void>("PATCH", "/api/users/" + id, changes),
  listUsers: () => http<User[]>("GET", "/api/users"),
  createUser: (b: { username: string; email?: string; password: string; role?: string }) =>
    http<User>("POST", "/api/users", b),
  deleteUser: (id: string) => http<void>("DELETE", `/api/users/${id}`),
  services: () => http<ServiceAccount[]>("GET","/api/services"),
  createService: (input: ServiceInput) => http<ServiceAccount>("POST","/api/services",input),
  deleteService: (id:string) => http<void>("DELETE","/api/services/"+id),
  listTokens: (service?:string) => http<APIToken[]>("GET", tokensPath(service)),
  createToken: (body:TokenInput,service?:string) => http<APIToken>("POST", tokensPath(service), body),
  deleteToken: (id:string,service?:string) => http<void>("DELETE",tokensPath(service)+"/"+id),
  rotateToken: (id:string,expiresDays:number,service?:string) => http<APIToken>("POST",tokensPath(service)+"/"+id+"/rotate",{expiresDays}),

  // key store
  listCredentials: () => http<Credential[]>("GET", "/api/credentials"),
  createCredential: (b: Record<string, unknown>) => http<Credential>("POST", "/api/credentials", b),
  updateCredential: (id: string, b: Record<string, unknown>) =>
    http<Credential>("PUT", `/api/credentials/${id}`, b),
  deleteCredential: (id: string) => http<void>("DELETE", `/api/credentials/${id}`),
  credentialPubKey: (id: string) => http<{ publicKey: string; type: string }>("GET", `/api/credentials/${id}/pubkey`),

  // repositories
  listRepositories: () => http<Repository[]>("GET", "/api/repositories"),
  getRepository: (id: string) => http<Repository>("GET", `/api/repositories/${id}`),
  createRepository: (b: { name: string; gitUrl: string; branch?: string; credentialId?: string | null; cacheEnabled?: boolean }) =>
    http<Repository>("POST", "/api/repositories", b),
  updateRepository: (id: string, b: Partial<Repository>) =>
    http<Repository>("PUT", `/api/repositories/${id}`, b),
  deleteRepository: (id: string) => http<void>("DELETE", `/api/repositories/${id}`),
  syncRepository: (id: string) =>
    http<{ repository: Repository; commit?: string; message?: string; error?: string }>(
      "POST",
      `/api/repositories/${id}/sync`,
      {},
    ),
  repoTree: (id: string) => http<FileNode[]>("GET", `/api/repositories/${id}/tree`),

  listProjects: () => http<Project[]>("GET", "/api/projects"),
  getProject: (id: string) => http<Project>("GET", `/api/projects/${id}`),
  createProject: (b: {
    name: string;
    description?: string;
    slug?: string;
    repositoryId?: string;
    subPath?: string;
  }) => http<Project>("POST", "/api/projects", b),
  updateProject: (id: string, b: { name?: string; description?: string; slug?: string }) =>
    http<Project>("PUT", `/api/projects/${id}`, b),
  deleteProject: (id: string) => http<void>("DELETE", `/api/projects/${id}`),
  exportProject: (id: string) => http<Record<string, unknown>>("GET", `/api/projects/${id}/export`),
  importProject: (bundle: unknown) => http<Project>("POST", "/api/projects/import", bundle),
  candidates: (id:string) => http<{id:string; username:string}[]>("GET", "/api/projects/"+id+"/members/candidates"),
  visibility: (id:string, visibility:string) => http<void>("PUT", "/api/projects/"+id+"/members/visibility",{visibility}),
  directory: (id:string) => http<{enabled:boolean; rules:DirectoryRule[];users:GrantRow[]}>("GET", "/api/projects/"+id+"/members/directory"),
  syncDirectory: (id:string, rules:DirectoryRule[], apply:string) => http<{digest:string;rows:GrantRow[]}>("POST","/api/projects/"+id+"/members/directory",{rules,apply}),
  listMembers: (id: string) => http<ProjectMember[]>("GET", `/api/projects/${id}/members`),
  setMember: (id: string, userId: string, role: ProjectRole | string) =>
    http<{ ok: boolean }>("POST", `/api/projects/${id}/members`, { userId, role }),
  removeMember: (id: string, userId: string) =>
    http<{ ok: boolean }>("DELETE", `/api/projects/${id}/members/${userId}`),
  projectFiles: (id: string) => http<FileNode[]>("GET", `/api/projects/${id}/files`),
  projectRequirements: (id: string) => http<Requirements>("GET", `/api/projects/${id}/requirements`),
  readFile: (id: string, path: string) =>
    http<{ path: string; content: string; size: number }>(
      "GET",
      `/api/projects/${id}/file?path=${encodeURIComponent(path)}`,
    ),
  writeFile: (id: string, path: string, content: string) =>
    http<{ saved: boolean }>("PUT", `/api/projects/${id}/file`, { path, content }),
  gitCommit: (id: string, body: { files: { path: string; content: string }[]; message: string; branch: string }) =>
    http<{ branch: string; commit: string; pushed: boolean; prUrl: string }>("POST", `/api/projects/${id}/git-commit`, body),
  listBranches: (id: string) => http<PushedBranch[]>("GET", `/api/projects/${id}/branches`),
  deleteFile: (id: string, path: string) =>
    http<{ deleted: boolean }>("DELETE", `/api/projects/${id}/file?path=${encodeURIComponent(path)}`),
  renameFile: (id: string, from: string, to: string) =>
    http<{ path: string; renamed: boolean }>("POST", `/api/projects/${id}/rename`, { from, to }),
  // Upload a .tar.gz / .tgz / .tar / .zip archive into a local project (multipart).
  // For password-protected zips the server replies { encrypted: true }; the caller
  // re-invokes with the password. The thrown Error carries `.encrypted` so the UI
  // knows to prompt.
  uploadArchive: async (id: string, file: File, password?: string): Promise<{ extracted: number }> => {
    const fd = new FormData();
    fd.append("file", file);
    if (password) fd.append("password", password);
    const headers: Record<string, string> = {};
    const proj = currentProjectId();
    if (proj) headers["X-Project-Id"] = proj;
    const res = await fetch(`/api/projects/${id}/upload`, { method: "POST", credentials: "same-origin", headers, body: fd });
    if (!res.ok) {
      let message = `${res.status} ${res.statusText}`;
      let encrypted = false;
      try { const d = await res.json(); if (d?.error) message = d.error; encrypted = !!d?.encrypted; } catch { /* */ }
      throw Object.assign(new Error(message), { encrypted });
    }
    return res.json();
  },

  listInventories: (projectId: string) =>
    http<Inventory[]>("GET", `/api/projects/${projectId}/inventories`),
  createInventory: (projectId: string, b: { name: string; type?: string; content: string }) =>
    http<Inventory>("POST", `/api/projects/${projectId}/inventories`, b),
  updateInventory: (id: string, b: { name?: string; type?: string; content?: string }) =>
    http<Inventory>("PUT", `/api/inventories/${id}`, b),
  deleteInventory: (id: string) => http<void>("DELETE", `/api/inventories/${id}`),
  projectHosts: (id: string) => http<InventoryHosts>("GET", `/api/projects/${id}/inventory-hosts`),
  inventoryHistory: (id:string) => http<InventoryHistory>("GET", `/api/inventories/${id}/snapshots`),
  compareInventory: (id:string, from:string, to:string) => http<InventoryDiff>("GET", `/api/inventories/${id}/snapshots?`+new URLSearchParams({from,to})),
  inventoryHosts: (id: string) => http<InventoryHosts>("GET", `/api/inventories/${id}/hosts`),
  gatherFacts: (id: string, pattern?: string) =>
    http<{ gathered: string[]; count: number }>("POST", `/api/inventories/${id}/facts/gather${pattern ? `?pattern=${encodeURIComponent(pattern)}` : ""}`, {}),
  enableMonitor: (id: string, threshold?: number) =>
    http<{ monitored: number }>("POST", `/api/inventories/${id}/monitor${threshold ? `?threshold=${threshold}` : ""}`, {}),
  disableMonitor: (id: string) => http<{ removed: number }>("DELETE", `/api/inventories/${id}/monitor`),
  listMonitors: () => http<HostMonitor[]>("GET", "/api/monitors"),
  checkMonitors: () => http<{ checked: boolean }>("POST", "/api/monitors/check", {}),
  listHosts: () => http<HostFacts[]>("GET", "/api/hosts"),
  getHost: (host: string) => http<HostFacts>("GET", `/api/hosts/${encodeURIComponent(host)}`),
  deleteHost: (host: string) => http<void>("DELETE", `/api/hosts/${encodeURIComponent(host)}`),

  // schedules
  calendar: (id:string) => http<{policy: CalendarPolicy; manage:boolean; items:(ChangeWindow & {kind:string; unknown:boolean; conflict:boolean; blocked?:string})[]}>("GET", "/api/projects/"+encodeURIComponent(id)+"/calendar"),
  saveCalendar: (id:string, policy:CalendarPolicy) => http<CalendarPolicy>("PUT", "/api/projects/"+encodeURIComponent(id)+"/calendar",policy),
  listSchedules: (templateId?: string) =>
    http<Schedule[]>("GET", `/api/schedules${templateId ? `?templateId=${templateId}` : ""}`),
  schedulePreview: (cron: string, timezone: string) => http<{at:string;transition?:string}[]>("GET", "/api/schedules/preview?" + new URLSearchParams({cron, timezone})),
  createSchedule: (b: {
    timezone?: string;
    overlap?: string;
    templateId?: string;
    workflowId?: string;
    name?: string;
    cron?: string;
    once?: boolean;
    runAt?: string;
    active?: boolean;
  }) => http<Schedule>("POST", "/api/schedules", b),
  updateSchedule: (id: string, b: Partial<Schedule> & { runAt?: string }) =>
    http<Schedule>("PUT", `/api/schedules/${id}`, b),
  deleteSchedule: (id: string) => http<void>("DELETE", `/api/schedules/${id}`),

  // integrations (webhooks)
  listIntegrations: (templateId?: string) =>
    http<Integration[]>("GET", `/api/integrations${templateId ? `?templateId=${templateId}` : ""}`),
  createIntegration: (b: {
    templateId?: string;
    workflowId?: string;
    name?: string;
    authMethod?: IntegrationAuth;
    authHeader?: string;
    authSecret?: string;
    passPayload?: boolean;
    aliases?: string[];
  }) => http<Integration>("POST", "/api/integrations", b),
  updateIntegration: (
    id: string,
    b: Partial<{
      name: string;
      active: boolean;
      authMethod: IntegrationAuth;
      authHeader: string;
      authSecret: string;
      passPayload: boolean;
      aliases: string[];
    }>,
  ) => http<Integration>("PUT", `/api/integrations/${id}`, b),
  deleteIntegration: (id: string) => http<void>("DELETE", `/api/integrations/${id}`),

  // activity feed
  listActivity: (limit = 100, filters = "") => http<Activity[]>("GET", `/api/activity?limit=${limit}&${filters}`),
  overview: () => http<Overview>("GET", "/api/settings/security"),
  savePolicy: (policy: Policy) => http<void>("PUT", "/api/settings/security", policy),
  confirmAction: (code: string, send = false) => http<void>("POST", "/api/auth/2fa/confirm", { code, send }),
  codeCount: () => http<{remaining: number}>("GET", "/api/auth/2fa/recovery"),
  replaceCodes: (generate: boolean) => http<{codes: string[]}>(generate ? "POST" : "DELETE", "/api/auth/2fa/recovery", {}),

  // applications (execution backends)
  listApplications: () => http<Application[]>("GET", "/api/applications"),
  createApplication: (b: Partial<Application>) => http<Application>("POST", "/api/applications", b),
  updateApplication: (id: string, b: Partial<Application>) => http<Application>("PUT", `/api/applications/${id}`, b),
  deleteApplication: (id: string) => http<void>("DELETE", `/api/applications/${id}`),

  // API Explorer
  apiDocs: () => http<ApiDocs>("GET", "/api/meta/endpoints"),
  setDocsEnabled: (enabled: boolean) => http<{ docsEnabled: boolean }>("PUT", "/api/meta/docs", { enabled }),

  // notification channels
  getInsights: (params?: { projectId?: string; days?: number }) =>
    http<Insights>(
      "GET",
      `/api/insights?days=${params?.days ?? 14}${params?.projectId ? `&projectId=${encodeURIComponent(params.projectId)}` : ""}`,
    ),
  preflight:()=>http<Preflight>("GET","/api/settings/preflight"),
  recordRecovery:(result:RecoveryResult)=>http<RecoveryResult>("POST","/api/settings/recovery",result),
  getSystemInfo: () => http<SystemInfo>("GET", "/api/system"),
  getCluster: () => http<ClusterInfo>("GET", "/api/cluster"),
  getTaskSettings: () => http<{ maxDurationSec: number; longRunAlertSec: number; maxParallel: number }>("GET", "/api/settings/tasks"),
  setTaskSettings: (b: { maxDurationSec: number; longRunAlertSec: number; maxParallel: number }) =>
    http<{ maxDurationSec: number; longRunAlertSec: number; maxParallel: number }>("PUT", "/api/settings/tasks", b),
  getSyslog: () => http<SyslogConfig>("GET", "/api/settings/syslog"),
  setSyslog: (b: SyslogConfig) => http<SyslogConfig>("PUT", "/api/settings/syslog", b),
  getFlags: () => http<{ nonadminCreateProject: boolean }>("GET", "/api/settings/flags"),
  setFlags: (b: { nonadminCreateProject: boolean }) =>
    http<{ nonadminCreateProject: boolean }>("PUT", "/api/settings/flags", b),
  dispatchStatus: () => http<{ paused: boolean; reason?:string; until?:string }>("GET", "/api/maintenance/status"),
  resumeQueue: () => http<{id:string; project:string; schedule:string; scheduleId:string; name:string; status:string; created:string; workflow:boolean; protected:boolean}[]>("GET", "/api/settings/maintenance/queue"),
  cancelWaiting: (id:string, reason:string) => http("POST", "/api/settings/maintenance/cancel", {id,reason}),
  maintenance: (runs: number, audit: number) => http<{
    paused: boolean; queued: number; active: number; awaiting: number;
    runs: number; events: number; database: number; free: number | null;
  }>("GET", "/api/settings/maintenance?runsDays=" + runs + "&auditDays=" + audit),
  pauseDispatch: (paused: boolean, reason?:string, until?:string) => http<{paused: boolean;reason?:string;until?:string}>("PUT", "/api/settings/maintenance", { paused, reason, until }),
  getRetention: () => http<{ runsDays: number; auditDays: number }>("GET", "/api/settings/retention"),
  setRetention: (b: { runsDays: number; auditDays: number }) =>
    http<{ runsDays: number; auditDays: number }>("PUT", "/api/settings/retention", b),
  auditExportURL: () => "/api/audit/export",
  complianceReportURL: () => "/api/compliance/report",
  runsExportURL: (projectId?: string) =>
    `/api/runs/export${projectId ? `?projectId=${encodeURIComponent(projectId)}` : ""}`,
  listNotifications: () => http<NotificationChannel[]>("GET", "/api/notifications"),
  createNotification: (b: Partial<NotificationChannel>) =>
    http<NotificationChannel>("POST", "/api/notifications", b),
  updateNotification: (id: string, b: Partial<NotificationChannel>) =>
    http<NotificationChannel>("PUT", `/api/notifications/${id}`, b),
  deleteNotification: (id: string) => http<void>("DELETE", `/api/notifications/${id}`),
  testNotification: (id: string) => http<{ sent: boolean }>("POST", `/api/notifications/${id}/test`),
  listNotificationLogs: () => http<NotificationLog[]>("GET", "/api/notification-logs"),
  listRoles: () => http<CustomRole[]>("GET", "/api/roles"),
  createRole: (b: { name: string; description?: string; permissions: string[] }) => http<CustomRole>("POST", "/api/roles", b),
  updateRole: (id: string, b: Partial<CustomRole>) => http<CustomRole>("PUT", `/api/roles/${id}`, b),
  deleteRole: (id: string) => http<void>("DELETE", `/api/roles/${id}`),
  listSecretAccessLogs: () => http<SecretAccessLog[]>("GET", "/api/secret-access-logs"),

  // environments
  listEnvironments: () => http<Environment[]>("GET", "/api/environments"),
  getEnvironment: (id: string) => http<Environment>("GET", `/api/environments/${id}`),
  createEnvironment: (b: Partial<Environment>) => http<Environment>("POST", "/api/environments", b),
  updateEnvironment: (id: string, b: Partial<Environment>) =>
    http<Environment>("PUT", `/api/environments/${id}`, b),
  deleteEnvironment: (id: string) => http<void>("DELETE", `/api/environments/${id}`),

  // distributed runners
  listRunners: () => http<Runner[]>("GET", "/api/runners"),
  drainRunner:(id:string,draining:boolean)=>http<void>("PUT", "/api/runners/"+id+"/drain",{draining}),
  deleteRunner: (id: string) => http<void>("DELETE", `/api/runners/${id}`),

  // external secret backends (Vault, …)
  listSecretBackends: () => http<SecretBackend[]>("GET", "/api/secret-backends"),
  createSecretBackend: (b: Partial<SecretBackend>) => http<SecretBackend>("POST", "/api/secret-backends", b),
  updateSecretBackend: (id: string, b: Partial<SecretBackend>) =>
    http<SecretBackend>("PUT", `/api/secret-backends/${id}`, b),
  deleteSecretBackend: (id: string) => http<void>("DELETE", `/api/secret-backends/${id}`),
  testSecretBackend: (b: Partial<SecretBackend>) =>
    http<{ ok: boolean; message: string }>("POST", "/api/secret-backends/test", b),

  listTemplates: (projectId?: string) =>
    http<Template[]>("GET", `/api/templates${projectId ? `?projectId=${projectId}` : ""}`),
  listOrderedTemplates: () => http<Template[]>("GET", "/api/templates?order=manual"),
  reorderTemplates: (ids: string[]) => http<void>("PUT", "/api/templates/order", { ids }),
  listAllTemplates: () => http<Template[]>("GET", "/api/templates/all"),
  getTemplate: (id: string) => http<Template>("GET", `/api/templates/${id}`),
  createTemplate: (b: Partial<Template>) => http<Template>("POST", "/api/templates", b),
  updateTemplate: (id: string, b: Partial<Template>) =>
    http<Template>("PUT", `/api/templates/${id}`, b),
  deleteTemplate: (id: string) => http<void>("DELETE", `/api/templates/${id}`),
  // template views (saved filter tabs)
  listViews: () => http<TemplateView[]>("GET", "/api/views"),
  createView: (b: Partial<TemplateView>) => http<TemplateView>("POST", "/api/views", b),
  updateView: (id: string, b: Partial<TemplateView>) => http<TemplateView>("PUT", `/api/views/${id}`, b),
  deleteView: (id: string) => http<void>("DELETE", `/api/views/${id}`),

  previewLaunch: (body: Partial<LaunchRequest>, templateId?: string) =>
    http<TargetPreview>("POST", templateId ? "/api/templates/" + templateId + "/review" : "/api/runs/review", body),
  runTemplate: (id: string, overrides?: Partial<LaunchRequest>) =>
    http<Run>("POST", `/api/templates/${id}/run`, { timezone: browserTimezone(), ...(overrides ?? {}) }),

  listWorkflows: (projectId: string) => http<Workflow[]>("GET", `/api/projects/${projectId}/workflows`),
  listAllWorkflows: () => http<Workflow[]>("GET", "/api/workflows"),
  createWorkflow: (projectId: string, b: Partial<Workflow>) =>
    http<Workflow>("POST", `/api/projects/${projectId}/workflows`, b),
  getWorkflow: (id: string) => http<Workflow>("GET", `/api/workflows/${id}`),
  updateWorkflow: (id: string, b: Partial<Workflow>) => http<Workflow>("PUT", `/api/workflows/${id}`, b),
  listWorkflowVersions: (id: string) => http<WorkflowVersion[]>("GET", `/api/workflows/${id}/versions`),
  rollbackWorkflow: (id: string, versionId: string) => http<Workflow>("POST", `/api/workflows/${id}/rollback/${versionId}`, {}),
  deleteWorkflow: (id: string) => http<{ deleted: boolean }>("DELETE", `/api/workflows/${id}`),
  previewStages: (id:string, direct=false) => http<StagePreview>("POST", `/api/${direct?"templates":"workflows"}/${id}/stages`, {}),
  startStages: (id:string, plan:{port:number;recoveryId:string;requestId:string; fingerprint:string; deadline:string; batches:string[][]; reason:string; reference:string},direct=false) =>
    http<{id:string;runId:string;status:string}>("POST", `/api/${direct?"templates":"workflows"}/${id}/stages`, plan),
  continueStage: (id:string, previous:string) =>
    http<{id:string;runId:string;status:string}>("POST", `/api/workflow-runs/${id}/continue`, {previous}),
  runWorkflow: (id: string, variables?: Record<string, unknown>) =>
    http<WorkflowRun>("POST", `/api/workflows/${id}/run`, variables ? { variables } : {}),
  listWorkflowRuns: (params?: { projectId?: string; workflowId?: string }) => {
    const q = new URLSearchParams();
    if (params?.projectId) q.set("projectId", params.projectId);
    if (params?.workflowId) q.set("workflowId", params.workflowId);
    const qs = q.toString();
    return http<WorkflowRun[]>("GET", `/api/workflow-runs${qs ? `?${qs}` : ""}`);
  },
  getWorkflowRun: (id: string) => http<WorkflowRun>("GET", `/api/workflow-runs/${id}`),

  listRuns: (params?: { projectId?: string; status?: string; limit?: number }) => {
    const q = new URLSearchParams();
    if (params?.projectId) q.set("projectId", params.projectId);
    if (params?.status) q.set("status", params.status);
    if (params?.limit) q.set("limit", String(params.limit));
    const qs = q.toString();
    return http<Run[]>("GET", `/api/runs${qs ? `?${qs}` : ""}`);
  },
  getRun: (id: string) => http<{ run: Run; active: boolean }>("GET", `/api/runs/${id}`),
  runSecrets: (id: string) => http<Record<string, unknown>>("GET", `/api/runs/${id}/secrets`),
  createRun: (b: LaunchRequest) => http<Run>("POST", "/api/runs", { timezone: browserTimezone(), ...b }),
  cancelRun: (id: string) => http<{ status: string }>("POST", `/api/runs/${id}/cancel`),
  approveRun: (id: string) => http<{ status: string }>("POST", `/api/runs/${id}/approve`),
  rejectRun: (id: string) => http<{ status: string }>("POST", `/api/runs/${id}/reject`),
  deleteRun: (id: string) => http<{ deleted: number }>("DELETE", `/api/runs/${id}`),
  clearRuns: (projectId?: string) =>
    http<{ deleted: number }>("DELETE", `/api/runs${projectId ? `?projectId=${encodeURIComponent(projectId)}` : ""}`),
  runOutputURL: (id: string) => `/api/runs/${id}/output`,
  runLog: (id: string) => http<{ output: string; times: number[] }>("GET", `/api/runs/${id}/log`),
  listArtifacts: (id: string) => http<RunArtifact[]>("GET", `/api/runs/${id}/artifacts`),
  artifactURL: (runId: string, artifactId: string) => `/api/runs/${runId}/artifacts/${artifactId}`,
};

export function wsURL(path: string): string {
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  return `${proto}//${location.host}${path}`;
}
