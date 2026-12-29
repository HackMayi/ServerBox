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
  assert.equal(vm.progressLabel.value, "");
});

test("检查更新显示跑马灯，下载按字节更新进度", async (t) => {
  const show = t.mock.fn();
  let releaseCheck;
  const api = {
    ProductSettings: async () => ({}),
    CheckProductUpdate: () =>
      new Promise((resolve) => {
        releaseCheck = resolve;
      }),
    DownloadProductUpdate: async () => ({ installer: "setup.exe" }),
  };
  const scope = Vue.effectScope();
  t.after(() => scope.stop());
  const vm = scope.run(() =>
    setup(
      "./ProductSettings.vue",
      {
        api,
        document: { activeElement: {} },
        inject: () => ({ feedback: { value: { show } } }),
      },
      { active: true },
    ),
  );
  const settle = () => new Promise((resolve) => setImmediate(resolve));
  await settle();
  vm.check();
  await settle();
  assert.equal(vm.progressLabel.value, "正在检查更新…");
  assert.equal(vm.marquee.value, true);
  releaseCheck({ available: true, version: "1.9.7", size: 1048576 });
  await settle();
  assert.equal(vm.progressLabel.value, "");
  vm.confirmDownload.value = { close() {}, showModal() {} };
  vm.phase.value = "download";
  vm.received.value = 524288;
  vm.total.value = 1048576;
  assert.equal(vm.progressLabel.value, "正在下载 50%");
  assert.equal(vm.marquee.value, false);
  assert.equal(vm.percent.value, 50);
  vm.phase.value = "verify";
  assert.equal(vm.progressLabel.value, "正在校验下载内容…");
  assert.equal(vm.marquee.value, true);
});

test("重启后恢复已下载更新，活动 SSH 弹出确认", async (t) => {
  const show = t.mock.fn();
  const pending = {
    version: "1.9.7",
    directory: "C:/tmp/update",
    archive: "C:/tmp/update/pkg.zip",
    installer: "C:/tmp/update/ServerBox-setup.exe",
    manualInstall: false,
  };
  const api = {
    ProductSettings: async () => ({ activeSSH: 2, pending }),
    CheckProductUpdate: async () => ({ available: true, version: "1.9.7" }),
    CloseProductSSH: t.mock.fn(async () => {}),
    InstallProductUpdate: t.mock.fn(async () => {}),
  };
  const scope = Vue.effectScope();
  t.after(() => scope.stop());
  const vm = scope.run(() =>
    setup(
      "./ProductSettings.vue",
      {
        api,
        document: { activeElement: {} },
        inject: () => ({ feedback: { value: { show } }, tabs: { value: [] } }),
      },
      { active: true },
    ),
  );
  const settle = () => new Promise((resolve) => setImmediate(resolve));
  await settle();
  assert.equal(vm.downloaded.value.archive, pending.archive);
  assert.equal(vm.update.value.version, "1.9.7");
  vm.confirmSSH.value = { close() {}, showModal: t.mock.fn() };
  await vm.continueAfterSSH("install");
  assert.equal(vm.confirmSSH.value.showModal.mock.callCount(), 1);
  assert.equal(api.InstallProductUpdate.mock.callCount(), 0);
  vm.disconnectSSH.value = true;
  api.ProductSettings = async () => ({ activeSSH: 0, pending });
  vm.confirmSSHAction();
  await settle();
  await settle();
  await settle();
  assert.equal(api.CloseProductSSH.mock.callCount(), 1);
  assert.equal(api.InstallProductUpdate.mock.callCount(), 1);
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
