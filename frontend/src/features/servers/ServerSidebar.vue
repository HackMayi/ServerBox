<script setup>
import { computed, inject, watch } from "vue";
import { ChevronsDown, ChevronsUp } from "lucide-vue-next";
const {
  ref,
  Clock3,
  List,
  MoreHorizontal,
  Server,
  Plus,
  Search,
  ChevronDown,
  Star,
  servers,
  tabs,
  selected,
  current,
  filter,
  search,
  left,
  fold,
  loaded,
  input,
  view,
  leftSize,
  context,
  groupContext,
  groups,
  show,
  edit,
  openServer,
  sessionCode,
} = inject("workspace");
watch(
  [
    () => JSON.stringify(groups.value.map(([name]) => name)),
    view,
    filter,
    loaded,
  ],
  () => {
    fold.value = filter.value ? [] : groups.value.map(([name]) => name);
  },
  { immediate: true },
);
const allExpanded = computed(
  () =>
    groups.value.length > 0 &&
    groups.value.every(([name]) => !fold.value.includes(name)),
);
function toggleGroups() {
  fold.value = allExpanded.value ? groups.value.map(([name]) => name) : [];
}
</script>
<template>
  <aside v-show="left" :style="{ width: leftSize + 'px' }">
    <div class="sidehead">
      <h3>
        服务器<button
          class="add"
          title="添加服务器"
          :disabled="!loaded"
          @click="edit()"
        >
          <Plus />
        </button>
      </h3>
      <label class="search row"
        ><Search /><input
          ref="search"
          v-model="filter"
          placeholder="搜索服务器"
          @keydown.enter="groups[0] && openServer(groups[0][1][0])"
        /><kbd>Ctrl K</kbd></label
      >
    </div>
    <div class="switches">
      <button
        v-for="(icon, name) in { 全部: List, 收藏: Star, 最近: Clock3 }"
        :key="name"
        :class="{ chosen: view === name }"
        @click="view = name"
      >
        <component :is="icon" />{{ name }}
      </button>
    </div>
    <div v-if="groups.length" class="group-actions">
      <button
        :title="
          allExpanded ? '收起当前列表的全部分组' : '展开当前列表的全部分组'
        "
        @click="toggleGroups"
      >
        <ChevronsUp v-if="allExpanded" /><ChevronsDown v-else />{{
          allExpanded ? "全部收起" : "全部展开"
        }}
      </button>
    </div>
    <div class="list">
      <div v-for="[name, items] in groups" :key="name">
        <button
          class="group"
          :aria-expanded="!fold.includes(name)"
          @click="
            fold = fold.includes(name)
              ? fold.filter((n) => n !== name)
              : [...fold, name]
          "
          @contextmenu.prevent.stop="groupContext($event, name)"
        >
          <ChevronDown
            :style="{ rotate: fold.includes(name) ? '-90deg' : '' }"
          />{{ name }}<small>{{ items.length }}</small></button
        ><template v-if="!fold.includes(name)"
          ><div
            v-for="s in items"
            :key="s.ID"
            class="server"
            :class="{ selected: s.ID === current?.server.ID }"
          >
            <button
              class="target"
              @click="openServer(s)"
              @contextmenu.prevent="context($event, s)"
            >
              <Server /><span
                ><b>{{ s.Name }} <Star v-if="s.Favorite" class="fav" /></b
                ><code>{{ s.User }}@{{ s.Host }}</code></span
              ><i
                :class="{
                  live: tabs.some(
                    (t) =>
                      t.server.ID === s.ID &&
                      sessionCode(t.state) === 'connected',
                  ),
                }"
              /></button
            ><button class="edit" title="更多操作" @click="context($event, s)">
              <MoreHorizontal />
            </button></div
        ></template>
      </div>
      <small v-if="!groups.length">{{
        filter
          ? "未找到匹配的服务器"
          : view === "最近"
            ? "连接成功后会显示在这里"
            : view === "收藏"
              ? "右键服务器即可收藏"
              : "尚未添加服务器"
      }}</small>
    </div>
    <div class="inventory">
      <Server />{{ servers.length }} 台主机
      <small
        >{{
          tabs.filter(
            (t) => !t.container && sessionCode(t.state) === "connected",
          ).length
        }}
        个活动连接</small
      >
    </div>
  </aside>
</template>
<style scoped>
.group-actions {
  display: flex;
  justify-content: flex-end;
  gap: 4px;
  margin: 0 14px 4px;
  color: var(--muted);
}
.group-actions button {
  gap: 4px;
  padding: 5px 6px;
  font-size: 12px;
}
.group-actions svg {
  width: 14px;
  height: 14px;
}
</style>
