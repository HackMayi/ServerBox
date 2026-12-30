<script setup>
import { provide } from "vue";
import { useWorkspace } from "./useWorkspace.js";
import ServerSidebar from "../features/servers/ServerSidebar.vue";
import TerminalWorkspace from "../features/terminal/TerminalWorkspace.vue";
import WorkspaceDialog from "../features/settings/WorkspaceDialog.vue";
const workspace = useWorkspace();
provide("workspace", workspace);
const {
  FeedbackDialog,
  ref,
  Titlebar,
  ActivityRail,
  Operations,
  Palette,
  Splitter,
  Eraser,
  Plus,
  Search,
  X,
  PanelLeft,
  PanelRight,
  SquareTerminal,
  Star,
  Pencil,
  Trash2,
  FolderOpen,
  ArrowRight,
  Copy,
  Monitor,
  palette,
  mode,
  page,
  host,
  tunnelCount,
  showRight,
  duration,
  navigate,
  restoreConfig,
  containerTerminal,
  drag,
  startSort,
  servers,
  tabs,
  selected,
  current,
  online,
  panes,
  left,
  right,
  error,
  loaded,
  feedback,
  size,
  commands,
  closeToTray,
  recent,
  menu,
  leftSize,
  rightSize,
  toast,
  lastSeen,
  unread,
  action,
  beginRenameGroup,
  show,
  edit,
  openServer,
  select,
  requestClose,
  close,
  quick,
  duplicate,
  sessionCode,
} = workspace;
</script>
<template>
  <Titlebar
    :close-to-tray="closeToTray"
    :mode="mode"
    :page="page"
    :unread="unread"
    @navigate="navigate"
  />
  <Palette
    ref="palette"
    :servers="servers"
    :tabs="tabs"
    :current="current"
    :loaded="loaded"
    @connect="openServer"
    @select="select"
    @navigate="navigate"
    @add="edit()"
    @duplicate="duplicate"
    @close-tab="requestClose(current)"
  />
  <main @pointerdown="menu = null" @contextmenu.prevent>
    <ActivityRail
      :mode="mode"
      :files="current?.files"
      :count="tunnelCount"
      @navigate="navigate"
    />
    <ServerSidebar />
    <Splitter v-if="left" v-model="leftSize" side="left" />
    <article>
      <div class="tabs">
        <button title="切换服务器列表" @click="left = !left">
          <PanelLeft />
        </button>
        <button
          class="find-action"
          title="全局命令面板 Ctrl+Shift+P"
          @click="palette.open()"
        >
          <Search /><span v-if="!tabs.length">搜索功能或服务器</span
          ><kbd v-if="!tabs.length">Ctrl Shift P</kbd>
        </button>
        <div class="tabscroll">
          <div
            v-for="t in tabs"
            :id="t.id"
            :key="t.id"
            class="tab"
            :class="{
              active: t === current,
              sorting: drag?.moved && drag.id === t.id,
            }"
            @pointerdown="startSort($event, t.id)"
          >
            <button @click="select(t.id)">
              <i :class="{ live: sessionCode(t.state) === 'connected' }" />{{
                t.label ? "容器 · " + t.label : t.server.Name
              }}</button
            ><button title="关闭标签" @click="requestClose(t)"><X /></button>
          </div>
        </div>
        <button title="选择服务器 · Ctrl K" @click="quick"><Plus /></button
        ><button v-if="current" title="新建独立会话" @click="duplicate">
          <Copy /></button
        ><button
          v-if="mode === 'terminal'"
          title="切换状态面板"
          @click="right = !right"
        >
          <PanelRight />
        </button>
      </div>
      <Operations
        :last-seen="lastSeen"
        :recent="recent"
        :unread="unread"
        :error="error"
        @connect="openServer"
        @select="select"
        @edit="edit"
        :mode="mode"
        :host="host"
        :tabs="tabs"
        :commands="commands"
        :servers="servers"
        :loaded="loaded"
        @restored="restoreConfig"
        @navigate="navigate"
        @shell="containerTerminal"
        @quick="quick"
        @add="edit()"
      />
      <TerminalWorkspace />
    </article>
    <Splitter v-if="showRight" v-model="rightSize" side="right" />
    <aside v-if="showRight" class="right" :style="{ width: rightSize + 'px' }">
      <Monitor :id="sessionCode(host?.state) === 'connected' ? host.id : ''" />
      <section>
        <h3>
          常用命令<button title="管理常用命令" @click="show('commands')">
            <Plus />
          </button>
        </h3>
        <button
          class="cmd"
          v-for="(c, i) in commands"
          :key="i"
          :disabled="!online"
          title="填入终端，按回车执行"
          @click="panes[selected].insert(c)"
        >
          <code>{{ c }}</code><ArrowRight /></button
        ><small>填入终端后按回车执行</small>
      </section>
    </aside>
  </main>
  <div
    v-if="menu"
    class="popup"
    :style="{ top: menu.y + 'px', left: menu.x + 'px' }"
    @keydown.esc="menu = null"
    @focusout="
      !$event.currentTarget.contains($event.relatedTarget) && (menu = null)
    "
  >
    <button v-if="menu.group" @click="beginRenameGroup">
      <Pencil />修改分组名称
    </button>
    <template v-else>
      <button @click="action('open')"><SquareTerminal />新建独立会话</button>
      <button @click="action('files')"><FolderOpen />打开远程文件</button>
      <button @click="action('favorite')">
        <Star />{{ menu.s.Favorite ? "取消收藏" : "添加收藏" }}
      </button>
      <button @click="action('copy')"><Copy />复制地址</button>
      <button @click="action('edit')"><Pencil />编辑服务器</button>
      <button @click="action('forget')"><Eraser />清除保存的凭据</button>
      <button class="danger" @click="action('remove')">
        <Trash2 />删除配置
      </button>
    </template>
  </div>
  <div v-if="toast" role="status" class="toast">{{ toast }}</div>
  <footer>
    <i :class="{ live: online }" />{{
      online ? "已连接" : current ? "未连接" : "就绪"
    }}<code>{{ current?.server.Name }}</code
    ><code v-if="online" class="cwd">{{ current.cwd }}</code
    ><button v-if="tunnelCount" @click="navigate('tunnels')">
      隧道 {{ tunnelCount }}</button
    ><code v-if="sessionCode(host?.state) === 'connected'"
      >{{ host.latency ? host.latency + " ms · " : "" }}{{ duration }}</code
    ><code>SSH UTF-8 {{ size }} px</code>
  </footer>
  <WorkspaceDialog />
  <FeedbackDialog ref="feedback" />
</template>
