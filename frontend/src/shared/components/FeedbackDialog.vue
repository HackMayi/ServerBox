<script setup>
import { ref, nextTick } from "vue";
import { CircleCheck, CircleAlert } from "lucide-vue-next";
const dialog = ref(),
  title = ref(""),
  detail = ref(""),
  success = ref(false);
const queue = [];
function show(heading, message, ok = false, target) {
  queue.push({ heading, message, ok, target });
  if (queue.length === 1) return present();
}
async function present() {
  const current = queue[0];
  title.value = current.heading;
  detail.value = current.message;
  success.value = current.ok;
  await nextTick();
  dialog.value?.showModal();
}
function onClose() {
  const current = queue.shift();
  current?.target?.focus();
  if (queue.length) present();
}
defineExpose({ show });
</script>
<template>
  <dialog
    ref="dialog"
    class="feedback"
    aria-labelledby="feedback-title"
    aria-describedby="feedback-detail"
    @close="onClose"
  >
    <div class="result" :class="{ success }">
      <component :is="success ? CircleCheck : CircleAlert" aria-hidden="true" />
      <div>
        <strong id="feedback-title">{{ title }}</strong>
        <p id="feedback-detail">{{ detail }}</p>
      </div>
    </div>
    <button type="button" class="primary" autofocus @click="dialog.close()">
      确定
    </button>
  </dialog>
</template>
<style scoped>
.feedback {
  width: min(390px, 90vw);
  color: var(--text);
  background: var(--surface);
  box-shadow: 0 16px 60px #0003;
}
.result {
  display: flex;
  gap: 14px;
  align-items: flex-start;
}
.result svg {
  width: 24px;
  height: 24px;
  flex: none;
  color: var(--danger);
}
.success svg {
  color: var(--green);
}
strong {
  font-size: 17px;
  line-height: 24px;
}
p {
  margin: 8px 0 0;
  color: var(--muted);
  line-height: 1.6;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  user-select: text;
}
button {
  margin: 22px 0 0 auto;
  min-height: 44px;
  display: flex;
  min-width: 80px;
}
button:focus-visible {
  outline: 2px solid var(--blue);
  outline-offset: 3px;
}
</style>
