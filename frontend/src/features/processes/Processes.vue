<script setup>
import { api as bridgeApi } from "../../bridge/client.ts";
import { computed, inject, ref, shallowRef, watch } from "vue";
import { Activity, RefreshCw, Shield } from "lucide-vue-next";
import { useSnapshot } from "./processes.js";
const { feedback } = inject("workspace");
const props = defineProps({
  id: String,
  server: Object,
  active: Boolean,
  pid: Number,
});
const query = ref(""),
  sort = ref("CPU"),
  selected = ref(""),
  target = ref(0),
  pending = shallowRef(null),
  busy = ref(false),
  dialog = ref(null);
const paused = computed(() => !!pending.value || busy.value);
let epoch = 0,
  locating = false;
function cancel() {
  dialog.value?.close();
  pending.value = null;
}
function locate() {
  locating = !!props.pid;
  target.value = props.pid || 0;
  selected.value = "";
  query.value = "";
  cancel();
}
const { rows, loading, error, updated, interval, host, connected, refresh } =
  useSnapshot(
    props,
    (id) => bridgeApi.ListProcesses(id),
    () => {
      epoch++;
      busy.value = false;
      locate();
    },
    paused,
  );
watch(() => props.pid, locate);
const args = ref("");
const extra = ref(null);
const extraError = ref("");
async function showArgs() {
  const p = detail.value,
    identity = selected.value;
  if (args.value) {
    args.value = "";
    return;
  }
  try {
    const result = await bridgeApi.ProcessArgs(props.id, p.PID, p.Start);
    if (identity === selected.value) args.value = result || "无启动参数";
  } catch {
    if (identity === selected.value)
      args.value = "读取失败，请检查进程是否已退出或权限不足";
  }
}
async function copyPid() {
  try {
    await window.runtime.ClipboardSetText(String(detail.value.PID));
    feedback.value.show("复制成功", "已复制 PID", true);
  } catch {
    feedback.value.show("复制失败", "请检查剪贴板权限。");
  }
}
const key = (p) => `${p.PID}/${p.Start}/${p.Name}`;
const detail = computed(() =>
  rows.value.find((p) => key(p) === selected.value),
);
watch(
  selected,
  async (identity) => {
    args.value = "";
    extra.value = null;
    extraError.value = "";
    const p = detail.value;
    if (!identity || !p) return;
    try {
      const result = await bridgeApi.ProcessDetail(props.id, p.PID, p.Start);
      if (identity === selected.value) extra.value = result;
    } catch {
      if (identity === selected.value)
        extraError.value = "更多信息读取失败，进程可能已退出或权限不足";
    }
  },
  { flush: "sync" },
);
const parent = computed(() =>
  rows.value.find((p) => p.PID === detail.value?.PPID),
);
const states = {
  R: "运行",
  S: "睡眠",
  D: "不可中断",
  Z: "僵尸",
  T: "停止",
  t: "跟踪停止",
  I: "空闲",
};
function stateText(state) {
  const label = states[state?.[0]];
  return label ? `${state} · ${label}` : state;
}
function kib(n) {
  return n < 0 ? "不可读" : `${(n / 1024).toFixed(1)} MiB`;
}
function count(n) {
  return n < 0 ? "不可读" : String(n);
}
watch([rows, target], ([list, pid]) => {
  if (!pid || !locating) return;
  const p = list.find((p) => p.PID === pid);
  if (p) {
    selected.value = key(p);
    locating = false;
  }
});
watch(
  query,
  () => {
    selected.value = "";
  },
  { flush: "sync" },
);
const visible = computed(() => {
  const q = query.value.trim().toLowerCase();
  return rows.value
    .filter((p) =>
      target.value
        ? p.PID === target.value
        : [p.PID, p.Name, p.User, p.State].join(" ").toLowerCase().includes(q),
    )
    .sort((a, b) =>
      sort.value === "Name"
        ? a.Name.localeCompare(b.Name)
        : sort.value === "PID"
          ? a.PID - b.PID
          : b[sort.value] - a[sort.value] || a.PID - b.PID,
    );
});
function ask(signal) {
  if (
    !connected.value ||
    paused.value ||
    loading.value ||
    error.value ||
    !detail.value ||
    detail.value.Protected
  )
    return;
  pending.value = { p: detail.value, signal };
  dialog.value.showModal();
}
async function execute() {
  const action = pending.value;
  if (!action || busy.value || !connected.value || detail.value !== action.p)
    return;
  const current = epoch;
  busy.value = true;
  cancel();
  try {
    await bridgeApi.SignalProcess(props.id, action.p, action.signal, true);
    if (current === epoch)
      feedback.value.show(
        "信号已发送",
        `已向 PID ${action.p.PID} 发送 ${action.signal}`,
        true,
      );
  } catch (e) {
    if (current === epoch) feedback.value.show("发送信号失败", String(e));
  } finally {
    if (current === epoch) {
      busy.value = false;
      refresh();
    }
  }
}
function duration(s) {
  return `${Math.floor(s / 86400)} 天 ${[Math.floor(s / 3600) % 24, Math.floor(s / 60) % 60, s % 60].map((n) => String(n).padStart(2, "0")).join(":")}`;
}
</script>
<template>
  <section class="snapshot">
    <header>
      <Activity :size="18" /><strong>进程</strong
      ><span class="grow" :title="host">{{ host }}</span
      ><select v-model="interval" aria-label="自动刷新">
        <option :value="0">手动刷新</option>
        <option v-for="s in [5, 15, 30]" :key="s" :value="s">
          每 {{ s }} 秒
        </option></select
      ><button :disabled="!connected || loading || paused" @click="refresh">
        <RefreshCw :size="14" />刷新
      </button>
    </header>
    <div class="tools">
      <button v-if="target" @click="target = 0">PID {{ target }} ×</button
      ><input
        class="grow"
        type="search"
        v-model="query"
        @input="target = 0"
        placeholder="搜索 PID、名称、用户或状态"
        aria-label="搜索进程"
      /><select v-model="sort" aria-label="进程排序">
        <option value="CPU">CPU ↓</option>
        <option value="RSS">内存 ↓</option>
        <option value="Seconds">运行时长 ↓</option>
        <option value="PID">PID ↑</option>
        <option value="Name">名称 ↑</option>
      </select>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="list">
      <div class="grid labels">
        <span>PID</span><span>进程</span><span class="extra">用户</span
        ><span>状态</span><span title="进程运行期间的平均 CPU 占用">CPU</span
        ><span>内存 MiB</span>
      </div>
      <button
        class="grid row"
        v-for="p in visible"
        :key="key(p)"
        :aria-pressed="selected === key(p)"
        @click="selected = selected === key(p) ? '' : key(p)"
      >
        <span>{{ p.PID }}</span><span :title="p.Name"
          ><Shield v-if="p.Protected" :size="12" /> {{ p.Name }}</span
        ><span class="extra">{{ p.User }}</span
        ><span>{{ p.State }}</span
        ><b>{{ p.CPU }}%</b><span>{{ (p.RSS / 1024).toFixed(1) }}</span>
      </button>
      <p v-if="!visible.length">
        {{
          !connected
            ? "等待 SSH 连接"
            : loading
              ? "正在读取进程…"
              : target
                ? "未找到该 PID，进程可能已退出"
                : "没有匹配的进程"
        }}
      </p>
    </div>
    <aside v-if="detail" class="inspect">
      <div class="tools">
        <strong class="grow" :title="detail.Name"
          >{{ detail.Name }} · {{ detail.PID }}</strong
        ><span v-if="detail.Protected">受保护 / 只读</span
        ><template v-else
          ><button
            :disabled="loading || paused || !!error"
            @click="ask('TERM')"
          >
            结束 TERM</button
          ><button
            class="danger"
            :disabled="loading || paused || !!error"
            @click="ask('KILL')"
          >
            强制 KILL
          </button></template
        ><button aria-label="关闭详情" @click="selected = ''">×</button>
      </div>
      <dl class="facts">
        <div>
          <dt>PID</dt>
          <dd>{{ detail.PID }}</dd>
        </div>
        <div>
          <dt>父进程</dt>
          <dd>
            {{ detail.PPID
            }}{{ parent ? ` · ${parent.Name}` : "" }}
          </dd>
        </div>
        <div>
          <dt>用户</dt>
          <dd>{{ detail.User }}（UID {{ detail.UID }}）</dd>
        </div>
        <div>
          <dt>状态</dt>
          <dd>{{ stateText(detail.State) }}</dd>
        </div>
        <div>
          <dt>CPU</dt>
          <dd>{{ detail.CPU }}%</dd>
        </div>
        <div>
          <dt>内存</dt>
          <dd>
            {{ (detail.RSS / 1024).toFixed(1) }} MiB · {{ detail.Memory }}%
          </dd>
        </div>
        <div>
          <dt>运行时长</dt>
          <dd>{{ duration(detail.Seconds) }}</dd>
        </div>
        <div>
          <dt>启动时间</dt>
          <dd>
            {{ new Date(Date.now() - detail.Seconds * 1000).toLocaleString() }}
          </dd>
        </div>
        <div>
          <dt>线程</dt>
          <dd>{{ extra ? extra.Threads : extraError ? "—" : "读取中…" }}</dd>
        </div>
        <div>
          <dt>优先级</dt>
          <dd>
            {{
              extra
                ? `nice ${extra.Nice} · ${extra.Priority}`
                : extraError
                  ? "—"
                  : "读取中…"
            }}
          </dd>
        </div>
        <div>
          <dt>虚拟内存</dt>
          <dd>{{ extra ? kib(extra.VSZ) : extraError ? "—" : "读取中…" }}</dd>
        </div>
        <div>
          <dt>Swap</dt>
          <dd>{{ extra ? kib(extra.Swap) : extraError ? "—" : "读取中…" }}</dd>
        </div>
        <div>
          <dt>打开文件</dt>
          <dd>{{ extra ? count(extra.FD) : extraError ? "—" : "读取中…" }}</dd>
        </div>
        <div class="wide">
          <dt>可执行文件</dt>
          <dd>{{ extra?.Exe || (extraError ? "—" : extra ? "无" : "读取中…") }}</dd>
        </div>
        <div class="wide">
          <dt>工作目录</dt>
          <dd>{{ extra?.Cwd || (extraError ? "—" : extra ? "无" : "读取中…") }}</dd>
        </div>
        <div class="wide">
          <dt>Cgroup</dt>
          <dd>
            {{ extra?.Cgroup || (extraError ? "—" : extra ? "无" : "读取中…") }}
          </dd>
        </div>
      </dl>
      <p v-if="extraError" class="inspect-error">{{ extraError }}</p>
      <div class="tools">
        <button @click="copyPid">复制 PID</button
        ><button @click="showArgs" title="启动命令可能包含敏感参数，仅临时显示">
          {{ args ? "隐藏" : "查看" }}启动命令
        </button>
      </div>
      <pre v-if="args" class="args">{{ args }}</pre>
    </aside>
    <footer>
      {{ visible.length }} / {{ rows.length }} 个进程 ·
      {{ busy ? "发送中…" : loading ? "刷新中…" : updated || "尚未刷新" }}
    </footer>
    <dialog ref="dialog" @cancel.prevent="cancel" aria-label="确认发送信号">
      <template v-if="pending"
        ><strong
          >确认{{
            pending.signal === "KILL" ? "强制终止" : "结束"
          }}进程？</strong
        >
        <p>
          {{ host }} · {{ pending.p.User }} · {{ pending.p.Name }}（PID
          {{ pending.p.PID }}）
        </p>
        <p>
          {{
            pending.signal === "KILL"
              ? "进程无法清理或保存数据，可能导致数据丢失。"
              : "请求进程退出，相关服务可能中断。"
          }}
        </p>
        <div class="tools">
          <button autofocus @click="cancel">取消</button
          ><button class="danger" @click="execute">
            确认发送 {{ pending.signal }}
          </button>
        </div></template
      >
    </dialog>
  </section>
</template>
<style scoped src="./processes.css"></style>
<style scoped>
.grid {
  grid-template-columns: 68px minmax(0, 2fr) minmax(0, 1fr) 52px 70px 78px;
}
.grid > :nth-last-child(-n + 2) {
  text-align: right;
}
@container (max-width:620px) {
  .grid {
    grid-template-columns: 60px minmax(0, 1fr) 44px 62px 68px;
  }
  .extra {
    display: none;
  }
}
</style>
