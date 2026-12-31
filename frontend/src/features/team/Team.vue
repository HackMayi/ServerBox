<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import TeamWorkspace from "./TeamWorkspace.vue";
import { groupServers } from "../servers/groupServers.js";
import { computed, inject, nextTick, onMounted, onUnmounted, ref } from "vue";
import {
  Shield,
  Server,
  Users,
  Ban,
  Trash2,
  Download,
  Upload,
  RefreshCw,
  PlugZap,
  FolderOpen,
  Archive,
  ChevronRight,
  Check,
  KeyRound,
  Terminal,
} from "lucide-vue-next";

const setupGroups = [
  {
    label: "管理员入口",
    icon: Shield,
    items: [
      {
        mode: "deploy",
        icon: Server,
        title: "部署新网关",
        detail: "在 Linux 服务器上安装团队网关",
      },
      {
        mode: "connect",
        icon: PlugZap,
        title: "连接已有网关",
        detail: "使用网关地址和管理员令牌连接",
      },
    ],
  },
  {
    label: "加入或恢复",
    icon: Users,
    items: [
      {
        mode: "import",
        icon: KeyRound,
        title: "导入授权包",
        detail: "使用管理员提供的 .sbaccess 文件加入团队",
      },
      {
        mode: "backup",
        icon: Archive,
        title: "导入网关备份",
        detail: "使用备份文件和口令恢复网关配置",
      },
    ],
  },
];
const props = defineProps({
  servers: { type: Array, required: true },
});
const emit = defineEmits(["restored"]);
const api = bridgeApi;
const { feedback } = inject("workspace");
function notify(title, detail = "", ok = false) {
  feedback.value?.show(title, detail, ok);
}
const busy = ref(false);
const status = ref(null);
const development = ref(false);
const gatewayChannel = computed(() => status.value?.profile?.channel || "");
const page = ref("servers");
const loading = ref(true);
const memberQuery = ref("");
const visibleMembers = computed(() => {
  const query = memberQuery.value.trim().toLowerCase();
  return (status.value?.members || []).filter((m) =>
    m.name.toLowerCase().includes(query),
  );
});
const wizardStep = ref(1);
const setupMode = ref("");
const hostSource = ref("saved");
const deploy = ref({
  serverId: "",
  host: "",
  port: 22,
  user: "",
  authMode: "key",
  key: "",
  secret: "",
  name: "ServerBox Gateway",
  url: "",
  sshHost: "",
  sshPort: 2222,
  httpsPort: 8443,
  dir: "/opt/serverbox-gateway",
});
const connect = ref({
  url: "",
  adminToken: "",
  fingerprint: "",
  sshHost: "",
  sshPort: 2222,
});
const backupPass = ref("");
const backupPass2 = ref("");
const memberName = ref("");
const creating = ref(false);
const initialGrants = ref([]);
function openCreate() {
  const ids = (status.value.servers || []).map((s) => s.id);
  initialGrants.value = selectedServers.value.length
    ? ids.filter((id) => selectedServers.value.includes(id))
    : ids;
  memberName.value = "";
  creating.value = true;
}
const removal = ref(null);
const removeDialog = ref(null);
const gatewayDialog = ref(null);
const selectedServers = ref([]);
const grantServers = ref({});
const steps = ref([]);
const deploying = ref(false);
const deployError = ref("");
const deployProgress = ref({
  current: "",
  steps: [],
  index: 0,
  total: 8,
  failed: false,
});
let stopDeploy;
const admin = computed(() => status.value?.profile?.role === "admin");
const member = computed(() => status.value?.profile?.role === "member");
const directServers = computed(() =>
  props.servers.filter(
    (s) =>
      s.AuthMode !== "gateway" && !String(s.Key || "").startsWith("gateway:"),
  ),
);
const deployHostName = computed(() => {
  const profile = status.value?.profile || {};
  if (profile.sshHost) return String(profile.sshHost);
  try {
    return new URL(profile.url).hostname;
  } catch {
    return "";
  }
});
const deployServerAvailable = computed(() => {
  const profile = status.value?.profile || {};
  if (
    profile.deployServerId &&
    profile.deployServerId !== "deploy-manual" &&
    directServers.value.some((s) => s.ID === profile.deployServerId)
  )
    return true;
  const host = deployHostName.value.toLowerCase();
  return (
    Boolean(host) &&
    directServers.value.filter(
      (s) => String(s.Host || "").toLowerCase() === host,
    ).length === 1
  );
});
const needsDeployAuth = computed(
  () => admin.value && !deployServerAvailable.value,
);
const removeAuth = ref({
  host: "",
  port: 22,
  user: "root",
  authMode: "password",
  key: "",
  secret: "",
});
const canRemoveAuth = computed(() => {
  if (!needsDeployAuth.value) return true;
  if (
    !removeAuth.value.host ||
    !removeAuth.value.user ||
    !removeAuth.value.port
  )
    return false;
  if (removeAuth.value.authMode === "key") return Boolean(removeAuth.value.key);
  if (removeAuth.value.authMode === "password")
    return Boolean(removeAuth.value.secret);
  return true;
});
const enrolledIds = computed(
  () => new Set((status.value?.servers || []).map((s) => s.id)),
);
const allSelected = computed(
  () =>
    directServers.value.length > 0 &&
    directServers.value.every((s) => selectedServers.value.includes(s.ID)),
);
const groupedDirectServers = computed(() => groupServers(directServers.value));
const wizardLabels = computed(() => {
  if (setupMode.value === "connect") return ["选择方式", "连接网关"];
  if (setupMode.value === "import") return ["选择方式", "导入授权"];
  if (setupMode.value === "backup") return ["选择方式", "导入网关"];
  if (setupMode.value === "deploy") return ["选择方式", "部署主机", "网关设置"];
  return ["选择方式"];
});
const canUseHost = computed(() => {
  if (hostSource.value === "saved") return Boolean(deploy.value.serverId);
  if (!deploy.value.host || !deploy.value.user || !deploy.value.port)
    return false;
  if (deploy.value.authMode === "key") return Boolean(deploy.value.key);
  if (deploy.value.authMode === "password") return Boolean(deploy.value.secret);
  return true;
});
const deployPercent = computed(() => {
  const total = deployProgress.value.total || 8;
  return Math.min(100, Math.round((deployProgress.value.index / total) * 100));
});

function applyDeployProgress(event) {
  deployProgress.value = {
    current: event?.current || deployProgress.value.current,
    steps: event?.steps || [],
    index: Number(event?.index) || 0,
    total: Number(event?.total) || 8,
    failed: Boolean(event?.failed),
  };
  if (event?.error) deployError.value = String(event.error);
}
function listenDeploy() {
  stopDeploy =
    globalThis.window?.runtime?.EventsOn?.(
      "gateway:deploy",
      applyDeployProgress,
    ) ?? null;
}

async function refresh() {
  const next = await api.GatewayStatus();
  if (
    next.profile?.role !== status.value?.profile?.role ||
    next.profile?.url !== status.value?.profile?.url
  ) {
    page.value = "servers";
    selectedServers.value = [];
    creating.value = false;
    memberQuery.value = "";
  }
  status.value = next;
  if (status.value?.members) {
    for (const m of status.value.members) {
      grantServers.value[m.id] = [...(m.servers || [])];
    }
  }
}
async function reload() {
  loading.value = true;
  try {
    await refresh();
  } catch (e) {
    notify("团队状态读取失败", String(e));
  } finally {
    loading.value = false;
  }
}
async function applyDeployDefaults() {
  try {
    const product = await api.ProductSettings();
    development.value = Boolean(product?.development);
  } catch {
    development.value = false;
  }
  if (development.value) {
    deploy.value.name = "ServerBox Gateway Dev";
    deploy.value.sshPort = 2223;
    deploy.value.httpsPort = 8444;
    deploy.value.dir = "/opt/serverbox-gateway-dev";
    connect.value.sshPort = 2223;
  }
}
onMounted(() => {
  listenDeploy();
  applyDeployDefaults();
  reload();
});
onUnmounted(() => stopDeploy?.());

async function run(title, work) {
  if (busy.value) return;
  busy.value = true;
  try {
    await work();
    await refresh();
  } catch (e) {
    notify(title, String(e));
  } finally {
    busy.value = false;
  }
}
async function askDelete(m) {
  if (busy.value) return;
  removal.value = m;
  await nextTick();
  removeDialog.value?.showModal();
}
function cancelDelete() {
  removeDialog.value?.close();
  removal.value = null;
}
async function confirmDelete() {
  const target = removal.value;
  if (!target) return;
  cancelDelete();
  await run("删除失败", () => api.GatewayDelete(target.id));
}
async function askRemoveGateway() {
  if (busy.value) return;
  removeAuth.value = {
    host: deployHostName.value,
    port: 22,
    user: "root",
    authMode: "password",
    key: "",
    secret: "",
  };
  await nextTick();
  gatewayDialog.value?.showModal();
}
function cancelRemoveGateway() {
  gatewayDialog.value?.close();
}
async function pickRemoveKey() {
  const path = await api.PickKey();
  if (path) removeAuth.value.key = path;
}
async function confirmRemoveGateway() {
  if (needsDeployAuth.value && !canRemoveAuth.value) {
    notify(
      "删除网关失败",
      "请填写部署主机的 SSH 登录信息，才能删除服务器上的网关。",
    );
    return;
  }
  cancelRemoveGateway();
  await run("删除网关失败", async () => {
    const list = needsDeployAuth.value
      ? await api.GatewayRemoveDeploy({
          host: removeAuth.value.host,
          port: removeAuth.value.port,
          user: removeAuth.value.user,
          authMode:
            removeAuth.value.authMode === "password"
              ? "pass" + "word"
              : removeAuth.value.authMode,
          key: removeAuth.value.authMode === "key" ? removeAuth.value.key : "",
          secret: removeAuth.value.secret,
        })
      : await api.GatewayRemove(!member.value);
    emit("restored", list);
    wizardStep.value = 1;
    setupMode.value = "";
    notify(member.value ? "已退出团队" : "已删除网关", "", true);
  });
}
function toggle(list, id) {
  return list.includes(id) ? list.filter((x) => x !== id) : [...list, id];
}
function toggleAll() {
  selectedServers.value = allSelected.value
    ? []
    : directServers.value.map((s) => s.ID);
}
function serverName(id) {
  return (
    status.value?.servers?.find((s) => s.id === id)?.name ||
    props.servers.find((s) => s.ID === id)?.Name ||
    id
  );
}
function memberNameOf(id) {
  return status.value?.members?.find((m) => m.id === id)?.name || id;
}
function chooseMode(mode) {
  setupMode.value = mode;
  wizardStep.value = 2;
}
function selectedHost() {
  return directServers.value.find((s) => s.ID === deploy.value.serverId);
}
function fillAccessDefaults() {
  const host =
    hostSource.value === "saved" ? selectedHost()?.Host : deploy.value.host;
  if (!host) return;
  if (!deploy.value.sshHost) deploy.value.sshHost = host;
  if (!deploy.value.url) {
    deploy.value.url = `https://${host}:${deploy.value.httpsPort || (development.value ? 8444 : 8443)}`;
  }
}
function goHostNext() {
  if (!canUseHost.value) return;
  fillAccessDefaults();
  wizardStep.value = 3;
}
async function pickKey() {
  const path = await api.PickKey();
  if (path) deploy.value.key = path;
}
async function startDeploy() {
  if (busy.value) return;
  deploying.value = true;
  deployError.value = "";
  deployProgress.value = {
    current: "正在部署",
    steps: [],
    index: 0,
    total: 8,
    failed: false,
  };
  busy.value = true;
  try {
    const result = await api.GatewayDeploy(deployPayload());
    steps.value = result.steps || [];
    deployProgress.value = {
      current: "部署完成",
      steps: result.steps || [],
      index: (result.steps || []).length,
      total: 8,
      failed: false,
    };
    await refresh();
  } catch (e) {
    deployError.value = String(e);
    deployProgress.value = {
      ...deployProgress.value,
      current: "部署失败",
      failed: true,
    };
    notify("部署失败", String(e));
  } finally {
    busy.value = false;
    deploying.value = false;
  }
}
async function exportGateway() {
  if (backupPass.value !== backupPass2.value) {
    notify("请核对口令", "两次输入的备份口令不一致。");
    return;
  }
  const secret = backupPass.value;
  backupPass.value = backupPass2.value = "";
  await run("导出失败", async () => {
    if (await api.GatewayExport(secret)) {
      notify("已导出网关备份", "", true);
    }
  });
}
async function importGateway() {
  const secret = backupPass.value;
  backupPass.value = backupPass2.value = "";
  await run("导入失败", async () => {
    const list = await api.GatewayImport(secret);
    if (list) emit("restored", list);
  });
}
function deployPayload() {
  const payload = {
    serverId: hostSource.value === "saved" ? deploy.value.serverId : "",
    name: deploy.value.name,
    url: deploy.value.url,
    sshHost: deploy.value.sshHost,
    sshPort: deploy.value.sshPort,
    httpsPort: deploy.value.httpsPort,
    dir: deploy.value.dir,
  };
  if (hostSource.value === "manual") {
    payload.host = deploy.value.host;
    payload.port = deploy.value.port;
    payload.user = deploy.value.user;
    payload.authMode =
      deploy.value.authMode === "password"
        ? "pass" + "word"
        : deploy.value.authMode;
    payload.key = deploy.value.authMode === "key" ? deploy.value.key : "";
    payload.secret = deploy.value.secret;
  }
  return payload;
}
</script>
<template>
  <div class="team" :aria-busy="busy || loading">
    <div class="sheet">
      <div class="card-head">
        <h1><Users />团队网关</h1>
        <button :disabled="busy || loading" @click="reload">
          <RefreshCw />{{ loading ? "刷新中…" : "刷新" }}
        </button>
      </div>
      <p v-if="!status" class="empty" role="status">
        {{ loading ? "正在读取网关状态…" : "无法读取网关状态，请刷新重试。" }}
      </p>
      <section
        v-else-if="!status.configured"
        class="setup"
        :class="{ editing: wizardStep > 1 }"
      >
        <div v-if="wizardStep === 1" class="intro">
          <h2>接入团队</h2>
          <p class="hint">
            {{
              development
                ? "当前是开发版，将使用独立的开发网关目录和端口，不会覆盖正式版网关。"
                : "已有授权包可直接加入团队。管理服务器和成员，请使用管理员入口。"
            }}
          </p>
        </div>
        <ol v-else class="wizard" aria-label="网关设置步骤">
          <li
            v-for="(label, index) in wizardLabels"
            :key="label"
            :aria-current="wizardStep === index + 1 ? 'step' : undefined"
            :class="{
              current: wizardStep === index + 1,
              done: wizardStep > index + 1,
            }"
          >
            <span
              ><Check
                v-if="wizardStep > index + 1"
                aria-hidden="true"
              /><template v-else>{{ index + 1 }}</template></span
            >{{ label }}
          </li>
        </ol>

        <div v-if="wizardStep === 1" class="choices">
          <div
            v-for="group in setupGroups"
            :key="group.label"
            class="choice-group"
          >
            <h3><component :is="group.icon" />{{ group.label }}</h3>
            <button
              v-for="choice in group.items"
              :key="choice.mode"
              type="button"
              class="choice"
              @click="chooseMode(choice.mode)"
            >
              <component :is="choice.icon" aria-hidden="true" />
              <span
                ><strong>{{ choice.title }}</strong
                ><small>{{ choice.detail }}</small></span
              >
              <ChevronRight aria-hidden="true" />
            </button>
          </div>
        </div>

        <form
          v-else-if="setupMode === 'deploy' && wizardStep === 2"
          @submit.prevent="goHostNext"
        >
          <div class="source" role="group" aria-label="部署主机来源">
            <button
              type="button"
              :aria-pressed="hostSource === 'saved'"
              @click="hostSource = 'saved'"
            >
              已保存服务器
            </button>
            <button
              type="button"
              :aria-pressed="hostSource === 'manual'"
              @click="hostSource = 'manual'"
            >
              手动输入
            </button>
          </div>
          <label v-if="hostSource === 'saved'"
            >部署主机
            <select v-model="deploy.serverId" required>
              <option value="">选择已保存的服务器</option>
              <option v-for="s in directServers" :key="s.ID" :value="s.ID">
                {{ s.Group || "默认分组" }} / {{ s.Name }} · {{ s.Host }}
              </option>
            </select>
          </label>
          <template v-else>
            <div class="row fields">
              <label
                >地址或域名<input
                  v-model.trim="deploy.host"
                  required
                  placeholder="IP 地址或域名"
              /></label>
              <label
                >端口<input
                  v-model.number="deploy.port"
                  type="number"
                  min="1"
                  max="65535"
                  required
              /></label>
            </div>
            <div class="row fields">
              <label>用户名<input v-model.trim="deploy.user" required /></label>
              <label
                >认证方式
                <select v-model="deploy.authMode">
                  <option value="key">SSH 私钥</option>
                  <option value="password">密码登录</option>
                  <option value="agent">本机 SSH Agent</option>
                </select>
              </label>
            </div>
            <label v-if="deploy.authMode === 'key'"
              >私钥
              <div class="row">
                <input
                  v-model.trim="deploy.key"
                  required
                  placeholder="选择本机私钥文件"
                />
                <button type="button" @click="pickKey">
                  <FolderOpen />选择
                </button>
              </div>
            </label>
            <label v-else-if="deploy.authMode === 'password'"
              >登录密码
              <input
                v-model="deploy.secret"
                type="password"
                required
                autocomplete="off"
              />
            </label>
            <label v-if="deploy.authMode === 'key'"
              >私钥口令
              <input
                v-model="deploy.secret"
                type="password"
                autocomplete="off"
                placeholder="可选"
              />
            </label>
          </template>
          <div class="row actions">
            <button type="button" @click="wizardStep = 1">上一步</button>
            <button class="primary" :disabled="!canUseHost">下一步</button>
          </div>
        </form>

        <div
          v-else-if="
            setupMode === 'deploy' &&
            wizardStep === 3 &&
            (deploying || deployError)
          "
          class="progress-block"
          role="status"
        >
          <strong>{{ deployProgress.current || "正在部署" }}</strong>
          <div
            class="progress"
            :class="{ marquee: deploying && !deployProgress.index }"
            role="progressbar"
            :aria-valuemin="0"
            :aria-valuemax="100"
            :aria-valuenow="deployPercent"
            :aria-label="deployProgress.current || '部署进度'"
          >
            <i
              :style="
                deploying && !deployProgress.index
                  ? null
                  : { width: `${deployPercent}%` }
              "
            ></i>
          </div>
          <ol class="progress-steps">
            <li v-for="step in deployProgress.steps" :key="step" class="done">
              {{ step }}
            </li>
            <li v-if="deploying && deployProgress.current" class="current">
              {{ deployProgress.current }}
            </li>
          </ol>
          <p v-if="deployError" class="error">{{ deployError }}</p>
          <div v-if="deployError" class="row actions">
            <button
              type="button"
              @click="
                deployError = '';
                wizardStep = 3;
              "
            >
              返回修改
            </button>
            <button class="primary" :disabled="busy" @click="startDeploy">
              重新部署
            </button>
          </div>
        </div>

        <form
          v-else-if="setupMode === 'deploy' && wizardStep === 3"
          @submit.prevent="startDeploy"
        >
          <label>网关名称<input v-model="deploy.name" /></label>
          <label
            >成员访问地址<input
              v-model="deploy.url"
              placeholder="https://gateway.example:8443"
          /></label>
          <label
            >SSH 对外地址<input v-model="deploy.sshHost" placeholder="可选"
          /></label>
          <div class="row fields">
            <label
              >HTTPS 端口<input v-model.number="deploy.httpsPort" type="number"
            /></label>
            <label
              >SSH 端口<input v-model.number="deploy.sshPort" type="number"
            /></label>
          </div>
          <label>远程目录<input v-model="deploy.dir" /></label>
          <div class="row actions">
            <button type="button" :disabled="busy" @click="wizardStep = 2">
              上一步
            </button>
            <button class="primary" :disabled="busy || !canUseHost">
              部署
            </button>
          </div>
        </form>

        <form
          v-else-if="setupMode === 'connect'"
          @submit.prevent="
            run('连接失败', () =>
              api.GatewayConnect(
                connect.url,
                connect.adminToken,
                connect.fingerprint,
                connect.sshHost,
                connect.sshPort,
              ),
            )
          "
        >
          <label
            >网关地址<input
              v-model="connect.url"
              placeholder="https://..."
              required
          /></label>
          <label
            >管理员令牌<input
              v-model="connect.adminToken"
              type="password"
              required
          /></label>
          <label
            >证书指纹<input v-model="connect.fingerprint" placeholder="可选"
          /></label>
          <label
            >SSH 对外地址<input v-model="connect.sshHost" placeholder="可选"
          /></label>
          <label
            >SSH 端口<input v-model.number="connect.sshPort" type="number"
          /></label>
          <div class="row actions">
            <button type="button" @click="wizardStep = 1">上一步</button>
            <button class="primary" :disabled="busy">连接</button>
          </div>
        </form>

        <div v-else-if="setupMode === 'import'" class="row actions">
          <button type="button" :disabled="busy" @click="wizardStep = 1">
            上一步
          </button>
          <button
            class="primary"
            :disabled="busy"
            @click="
              run('导入失败', async () => {
                const list = await api.GatewayImportAccess();
                if (list) emit('restored', list);
              })
            "
          >
            <Upload />导入 .sbaccess
          </button>
        </div>

        <form
          v-else-if="setupMode === 'backup'"
          @submit.prevent="importGateway"
        >
          <label
            >备份口令<input v-model="backupPass" type="password" required
          /></label>
          <div class="row actions">
            <button type="button" @click="wizardStep = 1">上一步</button>
            <button class="primary" :disabled="busy">
              <Upload />导入网关备份
            </button>
          </div>
        </form>

        <ol v-if="steps.length && setupMode !== 'deploy'" class="steps">
          <li v-for="step in steps" :key="step">{{ step }}</li>
        </ol>
      </section>

      <section v-else class="card status-card">
        <div class="status-main">
          <h2><Shield />{{ status.profile.name || "团队网关" }}</h2>
          <div class="pills">
            <span class="pill" :class="status.online ? 'ok' : 'bad'">{{
              status.online ? "在线" : "离线"
            }}</span>
            <span class="pill">{{
              status.profile.role === "admin" ? "管理员" : "成员"
            }}</span>
            <span v-if="gatewayChannel === 'dev'" class="pill">开发网关</span>
            <span v-else-if="gatewayChannel === 'release'" class="pill"
              >正式网关</span
            >
          </div>
        </div>
        <p class="url">{{ status.profile.url }}</p>
        <p v-if="status.error" class="error">{{ status.error }}</p>
        <div class="row actions">
          <button class="dangerous" :disabled="busy" @click="askRemoveGateway">
            <Trash2 />{{
              busy
                ? member
                  ? "正在退出…"
                  : "正在删除…"
                : member
                  ? "退出团队"
                  : "删除网关"
            }}
          </button>
        </div>
      </section>

      <TeamWorkspace v-if="status?.configured" v-model="page" :status="status">
        <section v-if="page === 'backup'" class="panel">
          <h2><Archive />网关备份</h2>
          <div class="row fields">
            <label
              >备份口令<input v-model="backupPass" type="password"
            /></label>
            <label
              >确认口令<input
                v-model="backupPass2"
                type="password"
                placeholder="仅导出时需要"
            /></label>
          </div>
          <div class="row actions">
            <button :disabled="busy" @click="exportGateway">
              <Download />导出网关
            </button>
            <button :disabled="busy" @click="importGateway">
              <Upload />导入网关
            </button>
          </div>
        </section>

        <section v-if="admin && page === 'servers'" class="panel">
          <div class="card-head">
            <h2><Server />接入服务器</h2>
            <button
              v-if="directServers.length"
              type="button"
              @click="toggleAll"
            >
              {{ allSelected ? "取消全选" : "全选" }}
            </button>
          </div>
          <p v-if="!directServers.length" class="empty">暂无本机服务器</p>
          <div v-else class="server-list">
            <div
              v-for="[group, items] in groupedDirectServers"
              :key="group"
              class="server-group"
            >
              <h3>{{ group }}</h3>
              <label
                v-for="s in items"
                :key="s.ID"
                class="server-item"
                :class="{ selected: selectedServers.includes(s.ID) }"
              >
                <input
                  type="checkbox"
                  :checked="selectedServers.includes(s.ID)"
                  @change="selectedServers = toggle(selectedServers, s.ID)"
                />
                <span>
                  <strong>{{ s.Name }}</strong>
                  <small>{{ s.User }}@{{ s.Host }}:{{ s.Port }}</small>
                </span>
                <em v-if="enrolledIds.has(s.ID)">已接入</em>
              </label>
            </div>
          </div>
          <div v-if="directServers.length" class="row actions">
            <span class="selection"
              >已选 {{ selectedServers.length }} /
              {{ directServers.length }} 台</span
            >
            <button
              class="primary"
              :disabled="busy || !selectedServers.length"
              @click="
                run('接入失败', async () => {
                  steps = await api.GatewayEnroll(selectedServers);
                })
              "
            >
              接入所选服务器
            </button>
          </div>
          <div v-if="status.servers?.length" class="enrolled">
            <h2>已接入服务器</h2>
            <div v-for="s in status.servers" :key="s.id" class="enrolled-item">
              <strong>{{ s.name }}</strong>
              <small>{{ s.user }}@{{ s.host }}:{{ s.port }}</small>
            </div>
          </div>
        </section>

        <section v-if="admin && page === 'members'" class="panel">
          <div class="card-head">
            <h2><Users />成员与授权</h2>
            <button
              v-if="!creating"
              class="primary"
              :disabled="busy"
              @click="openCreate"
            >
              新建成员
            </button>
          </div>
          <form
            v-if="creating"
            class="create"
            @submit.prevent="
              run('创建失败', async () => {
                await api.GatewayCreateMember(memberName, initialGrants);
                creating = false;
                memberQuery = '';
                memberName = '';
              })
            "
          >
            <label
              >成员名称<input
                v-model.trim="memberName"
                placeholder="输入成员名称"
                required
            /></label>
            <div>
              <div class="card-head">
                初始授权 · 已选 {{ initialGrants.length }} 台
                <button
                  v-if="status.servers?.length"
                  type="button"
                  @click="
                    initialGrants =
                      initialGrants.length === status.servers.length
                        ? []
                        : status.servers.map((s) => s.id)
                  "
                >
                  {{
                    initialGrants.length === status.servers.length
                      ? "取消全选"
                      : "全选"
                  }}
                </button>
              </div>
              <div v-if="status.servers?.length" class="server-list compact">
                <label
                  v-for="s in status.servers"
                  :key="s.id"
                  class="server-item"
                  :class="{ selected: initialGrants.includes(s.id) }"
                >
                  <input
                    type="checkbox"
                    v-model="initialGrants"
                    :value="s.id"
                  />
                  <span
                    ><strong>{{ s.name }}</strong
                    ><small>{{ s.host }}</small></span
                  >
                </label>
              </div>
              <p v-else class="hint">暂无已接入服务器</p>
            </div>
            <div class="row actions">
              <button type="button" :disabled="busy" @click="creating = false">
                取消
              </button>
              <button class="primary" :disabled="busy || !memberName">
                创建成员
              </button>
            </div>
          </form>
          <template v-else>
            <input
              v-if="status.members?.length"
              class="member-search"
              type="search"
              v-model="memberQuery"
              aria-label="搜索成员"
              placeholder="搜索成员名称"
            />
            <p v-if="!status.members?.length" class="empty">暂无成员</p>
            <p v-else-if="!visibleMembers.length" class="empty">
              没有匹配的成员
            </p>
            <details v-for="m in visibleMembers" :key="m.id" class="member">
              <summary>
                <ChevronRight aria-hidden="true" />
                <strong>{{ m.name }}</strong>
                <small>已授权 {{ m.servers?.length || 0 }} 台</small>
                <span class="pill" :class="m.disabled ? 'bad' : 'ok'">{{
                  m.disabled ? "已禁用" : "可用"
                }}</span>
              </summary>
              <div v-if="status.servers?.length" class="server-list compact">
                <label
                  v-for="s in status.servers"
                  :key="s.id"
                  class="server-item"
                  :class="{
                    selected: (grantServers[m.id] || []).includes(s.id),
                  }"
                >
                  <input
                    type="checkbox"
                    :checked="(grantServers[m.id] || []).includes(s.id)"
                    @change="
                      grantServers[m.id] = toggle(
                        grantServers[m.id] || [],
                        s.id,
                      )
                    "
                  />
                  <span>
                    <strong>{{ s.name }}</strong>
                    <small>{{ s.host }}</small>
                  </span>
                </label>
              </div>
              <p v-else class="empty">请先接入服务器</p>
              <div class="row">
                <button
                  :disabled="busy"
                  @click="
                    run('授权失败', () =>
                      api.GatewayGrant(m.id, grantServers[m.id] || []),
                    )
                  "
                >
                  保存授权
                </button>
                <button
                  :disabled="busy || m.disabled"
                  @click="run('导出失败', () => api.GatewayExportAccess(m.id))"
                >
                  <Download />导出授权包
                </button>
                <button
                  v-if="!m.disabled"
                  class="dangerous"
                  :disabled="busy"
                  @click="run('禁用失败', () => api.GatewayDisable(m.id))"
                >
                  <Ban />禁用并断开
                </button>
                <button
                  v-else
                  :disabled="busy"
                  @click="run('启用失败', () => api.GatewayEnable(m.id))"
                >
                  重新启用
                </button>
                <button
                  class="dangerous"
                  :disabled="busy"
                  @click="askDelete(m)"
                >
                  <Trash2 />删除
                </button>
              </div>
            </details>
          </template>
        </section>

        <section v-if="admin && page === 'sessions'" class="panel">
          <h2><Terminal />当前会话</h2>
          <p v-if="!status.sessions?.length" class="empty">暂无会话</p>
          <div v-else class="session-list">
            <div v-for="s in status.sessions" :key="s.id" class="session-item">
              <strong>{{ memberNameOf(s.memberId) }}</strong>
              <span>{{ serverName(s.serverId) }}</span>
              <small>{{ s.started }}</small>
            </div>
          </div>
        </section>

        <section v-if="member && page === 'servers'" class="panel">
          <div class="card-head">
            <h2><Server />已授权服务器</h2>
            <button
              :disabled="busy"
              @click="
                run('同步失败', async () => {
                  const list = await api.GatewaySyncServers();
                  emit('restored', list);
                })
              "
            >
              同步到服务器列表
            </button>
          </div>
          <p v-if="!status.servers?.length" class="empty">暂无授权服务器</p>
          <div v-else class="enrolled">
            <div v-for="s in status.servers" :key="s.id" class="enrolled-item">
              <strong>{{ s.name }}</strong>
              <small>{{ s.host }}</small>
            </div>
          </div>
        </section>
      </TeamWorkspace>
    </div>
    <dialog
      ref="removeDialog"
      aria-labelledby="team-remove-title"
      aria-describedby="team-remove-detail"
      @cancel.prevent="cancelDelete"
    >
      <template v-if="removal">
        <strong id="team-remove-title">确认删除 {{ removal.name }}？</strong>
        <p id="team-remove-detail">将立即断开其全部会话。</p>
        <div class="row dialog-actions">
          <button autofocus :disabled="busy" @click="cancelDelete">取消</button>
          <button class="dangerous" :disabled="busy" @click="confirmDelete">
            确认删除
          </button>
        </div>
      </template>
    </dialog>
    <dialog
      ref="gatewayDialog"
      aria-labelledby="team-gateway-remove-title"
      aria-describedby="team-gateway-remove-detail"
      @cancel.prevent="cancelRemoveGateway"
    >
      <strong id="team-gateway-remove-title">{{
        member ? "确认退出团队？" : "确认删除网关？"
      }}</strong>
      <p id="team-gateway-remove-detail">
        {{
          member
            ? "将清除本机授权，并移除已同步的团队服务器。"
            : "将停止并删除服务器上的网关容器和部署目录，同时清除本机配置。"
        }}
      </p>
      <div v-if="needsDeployAuth" class="remove-auth">
        <p>本机没有保存部署主机，需要 SSH 登录后才能删除服务器上的网关。</p>
        <div class="row fields">
          <label
            >地址或域名<input v-model.trim="removeAuth.host" required
          /></label>
          <label
            >端口<input
              v-model.number="removeAuth.port"
              type="number"
              min="1"
              max="65535"
              required
          /></label>
        </div>
        <div class="row fields">
          <label>用户名<input v-model.trim="removeAuth.user" required /></label>
          <label
            >认证方式
            <select v-model="removeAuth.authMode">
              <option value="key">SSH 私钥</option>
              <option value="password">密码登录</option>
              <option value="agent">本机 SSH Agent</option>
            </select>
          </label>
        </div>
        <label v-if="removeAuth.authMode === 'key'"
          >私钥
          <div class="row">
            <input
              v-model.trim="removeAuth.key"
              required
              placeholder="选择本机私钥文件"
            />
            <button type="button" @click="pickRemoveKey">
              <FolderOpen />选择
            </button>
          </div>
        </label>
        <label v-else-if="removeAuth.authMode === 'password'"
          >登录密码
          <input
            v-model="removeAuth.secret"
            type="password"
            required
            autocomplete="off"
          />
        </label>
        <label v-if="removeAuth.authMode === 'key'"
          >私钥口令
          <input
            v-model="removeAuth.secret"
            type="password"
            autocomplete="off"
            placeholder="可选"
          />
        </label>
      </div>
      <div class="row dialog-actions">
        <button
          type="button"
          autofocus
          :disabled="busy"
          @click="cancelRemoveGateway"
        >
          取消
        </button>
        <button
          type="button"
          class="dangerous"
          :disabled="busy || !canRemoveAuth"
          @click="confirmRemoveGateway"
        >
          {{ member ? "确认退出" : "确认删除" }}
        </button>
      </div>
    </dialog>
  </div>
</template>
<style scoped>
.team {
  container-type: inline-size;
  overflow: auto;
  overflow-wrap: anywhere;
  width: 100%;
  height: 100%;
  min-width: 0;
  line-height: 1.65;
  background: var(--canvas);
  color: var(--text);
}
.sheet {
  max-width: 1040px;
  margin: auto;
  padding: clamp(16px, 4cqw, 40px);
}
.hint {
  font-size: 13px;
  margin: 0;
}
.row > input {
  flex: 1 1 140px;
}
.url,
.error,
.session-item small,
.enrolled-item small {
  user-select: text;
}
.url {
  font:
    13px/1.6 Consolas,
    monospace;
}
.server-list {
  max-height: 280px;
  overflow: auto;
  padding: 5px;
  border: var(--border);
  border-radius: 7px;
  background: var(--canvas);
  color: var(--text);
}
.card-head,
.status-main,
.session-item,
.enrolled-item,
.member header,
.source {
  flex-wrap: wrap;
}
.row {
  justify-content: flex-start;
  flex-wrap: wrap;
}
.fields label {
  flex: 1;
  min-width: min(160px, 100%);
}
.actions {
  margin-top: 16px;
  justify-content: flex-end;
}
form .actions {
  border-top: var(--border);
  padding-top: 16px;
  margin-top: 2px;
}
.panel,
.setup {
  padding: 0;
  min-width: 0;
}
.setup {
  margin-top: 22px;
}
.setup.editing {
  max-width: 720px;
  margin-inline: auto;
  padding: clamp(14px, 3cqw, 22px);
  border: var(--border);
  border-radius: 10px;
  background: var(--surface);
}
.intro h2 {
  margin-bottom: 4px;
}
.choice-group {
  min-width: 0;
  background: var(--surface);
  border: var(--border);
  border-radius: 10px;
  padding: clamp(12px, 2cqw, 20px);
}
.choice-group h3 {
  justify-content: flex-start;
  font-weight: 600;
}
.choice-group h3 svg {
  color: var(--blue);
}
.choice-group button {
  width: 100%;
}
.choice + .choice {
  margin-top: 10px;
}
.create,
.member-search,
.choices {
  margin-top: 16px;
}
.selection {
  margin-right: auto;
  color: var(--muted);
  font-size: 13px;
}
.enrolled h2 {
  margin: 12px 0 4px;
  font-size: 14px;
}
.panel .empty {
  text-align: center;
  padding: 32px 0;
  border-top: var(--border);
}
.team input[type="checkbox"] {
  width: 16px;
  height: 16px;
  padding: 0;
  flex: none;
  accent-color: var(--blue);
}
.card-head,
.status-main {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.card-head h2,
.status-main h2 {
  margin: 0;
}
.status-card .url {
  margin: 8px 0 0;
  font-variant-numeric: tabular-nums;
}
.pills {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
.pill {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: 999px;
  border: 1px solid var(--line);
  background: var(--raised);
  color: var(--muted);
  font-size: 12px;
  line-height: 1.6;
}
.pill.ok {
  color: var(--green);
  border-color: color-mix(in srgb, var(--green) 40%, var(--line));
}
.pill.bad {
  color: var(--danger);
  border-color: color-mix(in srgb, var(--danger) 40%, var(--line));
}
.empty {
  margin: 10px 0 0;
  color: var(--muted);
}
.server-list {
  display: grid;
  gap: 10px;
  margin-top: 12px;
}
.server-group h3 {
  margin: 0 0 6px;
  font-size: 12px;
  font-weight: 600;
  color: var(--muted);
}
.server-item {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 0;
  padding: 8px 10px;
  border-radius: 5px;
  cursor: pointer;
}
.server-item:hover {
  background: var(--hover);
}
.server-item.selected {
  background: var(--selected);
}
.server-item span {
  display: grid;
  gap: 2px;
  min-width: 0;
  flex: 1;
}
.server-item strong {
  color: var(--text);
}
.server-item small {
  color: var(--muted);
  font-size: 12px;
}
.server-item em {
  font-style: normal;
  color: var(--green);
  font-size: 12px;
}
.server-list.compact {
  grid-template-columns: repeat(auto-fit, minmax(min(210px, 100%), 1fr));
  gap: 4px;
  margin-bottom: 12px;
}
.server-group h3 {
  background: var(--raised);
  border-radius: 5px;
  padding: 5px 10px;
}
.enrolled {
  display: grid;
  gap: 8px;
  margin-top: 12px;
}
.enrolled-item,
.session-item {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--canvas);
}
.enrolled-item small,
.session-item small,
.session-item span {
  color: var(--muted);
}
.session-list {
  display: grid;
  gap: 8px;
  margin-top: 10px;
}
.session-item {
  align-items: center;
}
h1,
h2 {
  display: flex;
  align-items: center;
  gap: 10px;
  font-weight: 600;
  font-size: 16px;
  margin: 0 0 14px;
}
h1 {
  margin: 0;
  font-size: 21px;
}
h1 svg,
h2 svg {
  color: var(--blue);
}
p,
.hint {
  color: var(--muted);
}
.card {
  border: var(--border);
  border-radius: 10px;
  padding: clamp(14px, 3cqw, 22px);
  margin-top: 16px;
  background: var(--surface);
}
.wizard {
  display: flex;
  gap: 8px;
  list-style: none;
  padding: 0;
  margin: 0 0 18px;
  padding-bottom: 16px;
  border-bottom: var(--border);
  flex-wrap: wrap;
}
.wizard li + li::before {
  content: "";
  width: clamp(10px, 4cqw, 40px);
  border-top: var(--border);
}
.wizard li {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--muted);
  font-size: 13px;
}
.wizard li span {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: 50%;
  border: 1px solid var(--line);
  background: var(--raised);
}
.wizard li.current,
.wizard li.done {
  color: var(--text);
}
.wizard li.current span,
.wizard li.done span {
  background: var(--blue);
  border-color: var(--blue);
  color: var(--on-accent);
}
.choices {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
button.choice {
  gap: 12px;
  padding: 16px;
  min-height: 86px;
  text-align: left;
  white-space: normal;
  background: var(--canvas);
  border-radius: 8px;
}
.choice > svg:first-child {
  color: var(--blue);
  width: 21px;
  height: 21px;
}
.choice span {
  flex: 1;
  display: grid;
  gap: 3px;
}
.choice small,
.choice > svg:last-child {
  color: var(--muted);
}
.choice:hover:enabled {
  border-color: var(--blue);
  background: var(--selected);
}
@container (max-width: 680px) {
  .choices {
    grid-template-columns: minmax(0, 1fr);
  }
  button.choice {
    min-height: 0;
    padding: 12px;
  }
}
.source {
  display: flex;
  gap: 8px;
  margin: 8px 0 4px;
}
.source button[aria-pressed="true"] {
  background: var(--selected);
  border-color: var(--blue);
}
label {
  display: grid;
  gap: 6px;
  min-width: 0;
  font-size: 14px;
  color: var(--text);
}
input,
select {
  background: var(--canvas);
  color: var(--text);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 8px 10px;
}
button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  background: var(--raised);
  color: var(--text);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 8px 12px;
  cursor: pointer;
}
button:hover:enabled {
  background: var(--hover);
}
button.primary {
  background: var(--blue);
  color: var(--on-accent);
  border-color: var(--blue);
  font-weight: 600;
}
button.primary:hover:enabled {
  filter: brightness(0.94);
}
button.dangerous {
  color: var(--danger);
  background: transparent;
}
button.dangerous:hover:enabled,
dialog button.dangerous {
  background: color-mix(in srgb, var(--danger) 12%, var(--surface));
  border-color: var(--danger);
}
button:disabled {
  opacity: 0.5;
}
button:focus-visible,
input:focus-visible,
select:focus-visible {
  outline: 2px solid var(--blue);
  outline-offset: 2px;
}
.member {
  border-bottom: var(--border);
}
.member[open] {
  padding-bottom: 14px;
}
.member summary {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 4px;
  list-style: none;
  cursor: pointer;
}
.member summary:hover,
.member[open] summary {
  color: var(--blue);
}
.member summary:focus-visible {
  outline: 2px solid var(--blue);
}
.member[open] summary svg {
  transform: rotate(90deg);
}
.member summary strong {
  flex: 1;
  min-width: 0;
}
.member summary small,
.pill {
  white-space: nowrap;
}
.member .row button {
  padding: 7px 10px;
  font-size: 13px;
}
.error {
  color: var(--danger);
}
.progress-block {
  display: grid;
  gap: 10px;
  padding: 14px;
  background: var(--raised);
  border: var(--border);
  border-radius: 8px;
}
.progress {
  position: relative;
  height: 8px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--canvas);
}
.progress i {
  display: block;
  height: 100%;
  width: 0;
  border-radius: inherit;
  background: var(--blue);
  transition: width 0.16s linear;
}
.progress.marquee i {
  width: 38%;
  animation: deploy-marquee 1.1s linear infinite;
}
@keyframes deploy-marquee {
  0% {
    transform: translateX(-120%);
  }
  100% {
    transform: translateX(280%);
  }
}
.progress-steps {
  margin: 0;
  padding-left: 18px;
  color: var(--muted);
}
.progress-steps .done {
  color: var(--green);
}
.progress-steps .current {
  color: var(--text);
}
.steps {
  color: var(--green);
}
@media (prefers-reduced-motion: reduce) {
  .progress.marquee i {
    width: 100%;
    animation: none;
    opacity: 0.7;
  }
}
ul {
  color: var(--text);
}
.team dialog {
  width: min(460px, 90vw);
  background: var(--surface);
  color: var(--text);
  border: 1px solid var(--line);
  border-radius: 10px;
  padding: 20px;
}
.team dialog p {
  margin: 12px 0 20px;
  color: var(--muted);
}
.dialog-actions {
  justify-content: flex-end;
}
.remove-auth {
  display: grid;
  gap: 10px;
  margin: 0 0 16px;
}
.remove-auth p {
  margin: 0;
}
</style>
