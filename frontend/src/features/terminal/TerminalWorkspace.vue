<script setup>
import { inject } from "vue";
const {
  sessionText,
  ref,
  Link2,
  Files,
  Splitter,
  Plus,
  Search,
  SquareTerminal,
  FolderOpen,
  RotateCw,
  Unplug,
  Console,
  mode,
  Editor,
  editing,
  layout,
  slots,
  grid,
  ratios,
  layouts,
  arrange,
  resizeGrid,
  fileSaved,
  changeDirectory,
  integrate,
  localStorage,
  servers,
  tabs,
  selected,
  current,
  online,
  panes,
  error,
  loaded,
  size,
  autoCopy,
  fileSize,
  notify,
  show,
  edit,
  unlock,
  select,
  close,
  sessionStatus,
  retry,
  duplicate,
  sessionCode,
  isInterrupted,
} = inject("workspace");
</script>
<template>
  <div v-show="mode === 'terminal'" class="terminal-workspace">
    <div v-if="!current" class="welcome">
      <SquareTerminal />
      <h1>连接服务器</h1>
      <p>
        {{
          error ||
          (servers.length
            ? "选择左侧服务器，或按 Ctrl K 搜索"
            : "选择私钥文件或粘贴私钥，保存后点击名称即可连接。")
        }}
      </p>
      <button class="primary" :disabled="!loaded" @click="edit()">
        <Plus />添加服务器</button
      ><small v-if="!servers.length">支持粘贴 SSH 命令自动填写</small>
    </div>
    <template v-else
      ><div class="meta">
        <span :class="{ prod: /生产|prod/i.test(current.server.Group) }">{{
          current.container ? "容器 · " + current.label : current.server.Group
        }}</span><code
          >{{ current.server.User }}@{{ current.server.Host }} :
          {{ current.server.Port }}</code
        >
        <div class="layouts">
          <button
            v-for="([icon, label], key) in layouts"
            :key="key"
            :title="label"
            :aria-label="label"
            :class="{ chosen: layout === key }"
            @click="arrange(key)"
          >
            <component :is="icon" />
          </button>
        </div>
        <button
          v-if="current.files && online"
          title="填入 Bash 目录联动命令（仅本次会话）"
          @click="integrate"
        >
          <Link2 /></button
        ><button
          v-if="!current.container"
          title="远程文件 · SFTP"
          :class="{ chosen: current.files }"
          @click="current.files = !current.files"
        >
          <FolderOpen />文件</button
        ><button title="搜索终端" @click="panes[selected].showFind()">
          <Search /></button
        ><button
          v-if="online"
          title="断开连接"
          @click="
            panes[selected].stop();
            sessionStatus(current, sessionText('disconnected'));
          "
        >
          <Unplug />
        </button></div
    ></template>
    <div
      ref="grid"
      v-show="current"
      class="term-grid"
      :class="layout"
      :style="{ '--col': ratios.x + '%', '--row': ratios.y + '%' }"
    >
      <div
        v-for="t in tabs"
        v-show="slots.includes(t.id)"
        :key="t.id"
        class="pane"
        :class="{ focused: t === current }"
        :style="{ order: slots.indexOf(t.id) }"
        @pointerdown.capture="t !== current && select(t.id)"
        @focusin="t !== current && slots.includes(t.id) && select(t.id)"
      >
        <button
          v-if="layout !== 'single'"
          class="pane-title"
          @dblclick="arrange('single')"
        >
          <i :class="{ live: sessionCode(t.state) === 'connected' }" />{{
            t.server.Name
          }}
          · {{ t.server.User }}@{{ t.server.Host }}
        </button>
        <div class="terminal-area">
          <Console
            :auto-copy="autoCopy"
            @cwd="(path) => (t.cwd = path)"
            @notify="notify"
            @zoom="
              (n) => {
                size = Math.max(12, Math.min(26, size + n));
                localStorage.size = size;
              }
            "
            :ref="(v) => (panes[t.id] = v)"
            :tab="t"
            :active="mode === 'terminal' && t === current"
            :size="size"
            @status="(s) => sessionStatus(t, s)"
            @unlock="unlock(t.server, t.id)"
          />
          <div
            v-if="sessionCode(t.state) === 'connecting'"
            class="terminal-loading"
            role="status"
            aria-live="polite"
          >
            <span class="terminal-loading-spinner" aria-hidden="true" />
            <span>{{ t.state }}</span>
          </div>
          <div v-else-if="sessionCode(t.state) !== 'connected'" class="notice">
            {{ t.state }}<button @click="retry(t)">
              <RotateCw />重新连接</button
            ><button
              v-if="isInterrupted(t.state)"
              @click="sessionStatus(t, '已断开')"
            >
              取消重连
            </button>
          </div>
        </div>
      </div>
      <button
        v-for="n in layouts[layout][2] - slots.length"
        :key="'empty' + n"
        class="empty-slot"
        :style="{ order: 5 }"
        @click="duplicate"
      >
        <Plus />复制当前会话
      </button>
      <div
        v-for="axis in layout === 'quad'
          ? ['x', 'y']
          : layout === 'single'
            ? []
            : [layout === 'columns' ? 'x' : 'y']"
        :key="axis"
        class="grid-handle"
        :class="axis"
        @pointerdown.prevent="$event.target.setPointerCapture($event.pointerId)"
        @pointermove="resizeGrid($event, axis)"
        @dblclick="ratios[axis] = 50"
      />
    </div>
    <Splitter v-if="current?.files" v-model="fileSize" side="bottom" />
    <template v-for="t in tabs" :key="'files' + t.id">
      <div
        v-if="t.files !== undefined"
        v-show="t === current && t.files"
        class="file-area"
        :style="{ height: fileSize + 'px' }"
      >
        <Files
          :id="t.id"
          :active="mode === 'terminal' && t === current && t.files"
          :online="sessionCode(t.state) === 'connected'"
          :cwd="t.cwd"
          :revision="t.fileRevision"
          @cd="(path) => changeDirectory(t, path)"
          @edit="(path) => (editing = { id: t.id, path })"
          @count="t.transferCount = $event"
          @close="t.files = false"
        />
      </div>
    </template>
    <Editor
      v-if="editing"
      :id="editing.id"
      :path="editing.path"
      @close="editing = null"
      @saved="fileSaved"
    />
  </div>
</template>
