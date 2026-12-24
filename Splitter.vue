<script setup>
const size = defineModel({ type: Number, required: true });
const props = defineProps({ side: String });
let origin, start;
function adjust(delta) {
  const horizontal = props.side === "bottom";
  size.value = Math.min(
    horizontal ? innerHeight * 0.48 : Math.min(440, innerWidth * 0.28),
    Math.max(horizontal ? 185 : 226, start + delta),
  );
}
function begin(e) {
  if (e.button !== 0) return;
  e.target.setPointerCapture(e.pointerId);
  origin = props.side === "bottom" ? e.clientY : e.clientX;
  start = size.value;
}
function move(e) {
  if (!e.target.hasPointerCapture(e.pointerId)) return;
  const delta = (props.side === "bottom" ? e.clientY : e.clientX) - origin;
  adjust(props.side === "left" ? delta : -delta);
}
function key(e) {
  if (!e.key.startsWith("Arrow")) return;
  start = size.value;
  adjust(
    (["ArrowRight", "ArrowDown"].includes(e.key) ? 12 : -12) *
      (props.side === "left" ? 1 : -1),
  );
}
</script>
<template>
  <div
    role="separator"
    tabindex="0"
    :aria-label="
      { left: '服务器列表宽度', right: '状态面板宽度', bottom: '文件面板高度' }[
        side
      ]
    "
    :aria-orientation="side === 'bottom' ? 'horizontal' : 'vertical'"
    :aria-valuenow="Math.round(size)"
    class="splitter"
    :class="side"
    title="拖动调整大小，双击复位"
    @dblclick="size = 260"
    @keydown="key"
    @pointerdown.prevent="begin"
    @pointermove="move"
  />
</template>
<style scoped>
.splitter {
  position: relative;
  flex: none;
  z-index: 2;
  width: 7px;
  margin: 0 -3.5px;
  cursor: col-resize;
  touch-action: none;
}
.bottom {
  height: 7px;
  width: 100%;
  margin: -3.5px 0;
  cursor: row-resize;
}
.splitter:is(:hover, :focus-visible, :active) {
  background: #58a6ff88;
}
</style>
