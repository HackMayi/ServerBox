import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { parse, compileScript } from "vue/compiler-sfc";
import * as Vue from "vue";

function setup(filename, bindings = {}, props = {}) {
  const { descriptor } = parse(
    readFileSync(new URL(filename, import.meta.url), "utf8"),
    { filename },
  );
  const script = compileScript(descriptor, { id: "feedback-test" });
  const imports = Object.fromEntries(
    Object.keys(script.imports).map((name) => [name, Vue[name]]),
  );
  const context = { ...imports, ...bindings };
  const component = Function(
    ...Object.keys(context),
    script.content
      .replace(/import[^;]+;/gs, "")
      .replace("export default", "return"),
  )(...Object.values(context));
  return component.setup(props, { expose() {} });
}

test("检查更新只弹一次，重复检查和失败均有独立反馈", async (t) => {
  const show = t.mock.fn();
  const target = {};
  const api = {
    ProductSettings: async () => ({}),
    CheckProductUpdate: async () => ({ available: false }),
  };
  const scope = Vue.effectScope();
  t.after(() => scope.stop());
  const vm = scope.run(() =>
    setup(
      "./ProductSettings.vue",
      {
        api,
        document: { activeElement: target },
        inject: () => ({ feedback: { value: { show } } }),
      },
      { active: true },
    ),
  );
  const settle = () => new Promise((resolve) => setImmediate(resolve));
  await settle();
  assert.equal(show.mock.callCount(), 0);
  vm.check();
  vm.check();
  await settle();
  assert.equal(show.mock.callCount(), 1);
  assert.deepEqual(show.mock.calls[0].arguments, [
    "检查更新",
    "当前已是最新稳定版本。",
    true,
    target,
  ]);
  vm.check();
  await settle();
  assert.equal(show.mock.callCount(), 2);
  api.CheckProductUpdate = async () => {
    throw new Error("网络超时");
  };
  vm.check();
  await settle();
  assert.deepEqual(show.mock.calls[2].arguments, [
    "检查更新失败",
    "网络超时",
    false,
    target,
  ]);
  assert.equal(vm.busy.value, false);
});

test("同时返回的结果按顺序展示，关闭后恢复焦点", async (t) => {
  const vm = setup("../../shared/components/FeedbackDialog.vue");
  const showModal = t.mock.fn();
  const target = { focus: t.mock.fn() };
  vm.dialog.value = { showModal };
  vm.show("检查更新", "已是最新版本", true, target);
  vm.show("操作失败", "网络超时");
  await Vue.nextTick();
  assert.equal(vm.title.value, "检查更新");
  assert.equal(showModal.mock.callCount(), 1);
  vm.onClose();
  await Vue.nextTick();
  assert.equal(target.focus.mock.callCount(), 1);
  assert.equal(vm.detail.value, "网络超时");
  assert.equal(vm.success.value, false);
  assert.equal(showModal.mock.callCount(), 2);
  vm.onClose();
});
