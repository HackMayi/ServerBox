<script setup>
import { inject } from "vue";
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
  groups,
  show,
  edit,
  openServer,
  sessionCode,
} = inject("workspace");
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
        @click="
          view = name;
          fold = [];
        "
      >
        <component :is="icon" />{{ name }}
      </button>
    </div>
    <div class="list">
      <div v-for="[name, items] in groups" :key="name">
        <button
          class="group"
          @click="
            fold = fold.includes(name)
              ? fold.filter((n) => n !== name)
              : [...fold, name]
          "
        >
          <ChevronDown
            :style="{ rotate: fold.includes(name) ? '-90deg' : '' }"
          />{{ name }}<small>{{ items.length }}</small></button
        ><template v-if="!fold.includes(name) || filter"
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
