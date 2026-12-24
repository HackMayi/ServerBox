<script setup>
import { computed, inject } from "vue";
import {
  ChevronRight,
  Folder,
  LockKeyhole,
  FileKey,
  Pencil,
  Server,
} from "lucide-vue-next";
import { groupServers } from "../servers/groupServers.js";

const { servers, edit } = inject("workspace");
const groups = computed(() =>
  groupServers(servers.value.filter((server) => server.Key)),
);
function address(server) {
  const host =
    server.Host.includes(":") && !server.Host.startsWith("[")
      ? `[${server.Host}]`
      : server.Host;
  return `${server.User}@${host}:${server.Port || 22}`;
}
</script>

<template>
  <small>点击服务器更换密钥。已加密的私钥不显示正文。</small>
  <p v-if="!groups.length">尚未关联密钥</p>
  <section v-else class="key-tree" aria-label="按服务器分组的密钥">
    <details v-for="[name, items] in groups" :key="name" open>
      <summary>
        <ChevronRight class="arrow" aria-hidden="true" />
        <Folder aria-hidden="true" />
        <strong>{{ name }}</strong>
        <span class="count">{{ items.length }} 台</span>
      </summary>
      <div class="branch">
        <button
          v-for="server in items"
          :key="server.ID"
          type="button"
          @click="edit(server)"
        >
          <Server aria-hidden="true" />
          <span class="identity">
            <b>{{ server.Name }}</b>
            <code>{{ address(server) }}</code>
            <span class="key">
              <template v-if="server.Key.startsWith('serverbox:dpapi:')">
                <LockKeyhole aria-hidden="true" />已加密私钥
              </template>
              <template v-else>
                <FileKey aria-hidden="true" />{{ server.Key }}
              </template>
            </span>
          </span>
          <Pencil class="edit" aria-hidden="true" />
        </button>
      </div>
    </details>
  </section>
</template>

<style scoped>
.key-tree {
  max-height: 60vh;
  overflow: auto;
  scrollbar-width: thin;
  padding: 2px;
}
details + details {
  margin-top: 6px;
}
summary,
button,
.key {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow-wrap: anywhere;
}
summary {
  list-style: none;
  padding: 0 12px;
  min-height: 44px;
  border-radius: 6px;
  background: var(--raised);
  cursor: pointer;
}
summary::-webkit-details-marker {
  display: none;
}
summary:focus-visible,
button:focus-visible {
  outline: 2px solid var(--blue);
}
svg {
  flex: none;
  width: 16px;
  height: 16px;
  color: var(--blue);
}
.arrow,
.edit,
code,
.count,
.key {
  color: var(--muted);
}
details[open] .arrow {
  transform: rotate(90deg);
}
.count,
.edit {
  margin-left: auto;
}
.count {
  white-space: nowrap;
  font-size: 12px;
}
.branch {
  margin: 4px 0 4px 19px;
  border-left: var(--border);
  padding-left: 15px;
}
.branch button {
  position: relative;
  width: 100%;
  background: transparent;
  text-align: left;
  white-space: normal;
  justify-content: flex-start;
  padding: 10px;
  gap: 10px;
}
.branch button::before {
  content: "";
  position: absolute;
  left: -15px;
  width: 15px;
  border-top: var(--border);
}
.branch button:hover,
summary:hover {
  background: var(--hover);
}
.identity {
  display: grid;
  min-width: 0;
  gap: 3px;
  line-height: 1.4;
}
.identity code {
  font-size: 13px;
  margin: 0;
}
.key {
  font-size: 12px;
  gap: 5px;
}
.key svg {
  width: 13px;
  height: 13px;
  color: inherit;
}
</style>
