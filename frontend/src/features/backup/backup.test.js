import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import {
  parse,
  compileScript,
  compileTemplate,
  compileStyle,
} from "vue/compiler-sfc";
import { createRenderer, h, nextTick } from "vue";

test("备份工作区编译、确认和单次双参数事件", async (t) => {
  const filename = "Backup.vue",
    id = "data-v-backup";
  const { descriptor, errors } = parse(
    readFileSync(new URL(filename, import.meta.url), "utf8"),
    { filename },
  );
  assert.deepEqual(errors, []);
  const script = compileScript(descriptor, { id });
  const template = compileTemplate({
    filename,
    id,
    source: descriptor.template.content,
    compilerOptions: { bindingMetadata: script.bindings },
  });
  assert.deepEqual(template.errors, []);
  for (const style of descriptor.styles) {
    assert.equal(style.scoped, true);
    assert.deepEqual(
      compileStyle({ filename, id, source: style.content, scoped: true })
        .errors,
      [],
    );
  }
  const source = script.content
    .replace(
      /from ["']([^"']+client\.ts)["']/g,
      (_, file) => `from "${new URL(file, import.meta.url).href}"`,
    )
    .replace(
      /from ["'](vue|lucide-vue-next)["']/g,
      (_, pkg) => `from '${import.meta.resolve(pkg)}'`,
    );
  const { default: component } = await import(
    "data:text/javascript," + encodeURIComponent(source)
  );
  const exports = [],
    imports = [];
  const calls = [],
    events = [],
    servers = [{ ID: "fresh" }],
    commands = ["pwd"];
  globalThis.window = {
    go: {
      main: {
        App: {
          BackupHistory: async () => [],
          BackupExportEncrypted: async (...args) => {
            exports.push(args);
            return true;
          },
          BackupOpenEncrypted: async (...args) => {
            imports.push(args);
            return { Token: "encrypted" };
          },
          BackupOpen: async () => ({ Token: "preview" }),
          BackupRestore: async (...args) => {
            calls.push(args);
            return { Servers: servers, Commands: commands };
          },
        },
      },
    },
  };
  t.after(() => delete globalThis.window);
  component.render = () => h("div");
  const renderer = createRenderer({
    createElement: () => ({}),
    insert() {},
    remove() {},
    patchProp() {},
  });
  const app = renderer.createApp(component, {
    servers: [
      { ID: "jump", Name: "跳板" },
      { ID: "target", Name: "目标", JumpID: "jump" },
      { ID: "other", Name: "其他" },
    ],
    commands: [],
    onRestored: (...args) => events.push(args),
  });
  const results = [];
  app.provide("workspace", {
    feedback: { value: { show: (...args) => results.push(args) } },
  });
  app.mount({});
  t.after(() => app.unmount());
  const state = app._instance.setupState;
  const settle = async () => {
    await new Promise((resolve) => setImmediate(resolve));
    await nextTick();
  };
  await settle();
  state.openFile();
  await settle();
  state.restore();
  assert.equal(calls.length, 0);
  state.confirmed = true;
  state.restore();
  state.restore();
  await settle();
  assert.deepEqual(calls, [["preview", "merge", []]]);
  assert.deepEqual(events, [[servers, commands]]);
  state.chooseTransfer("export");
  assert.deepEqual(state.selectedIDs, ["jump", "target", "other"]);
  state.selectedIDs = ["target"];
  assert.deepEqual(
    state.exportServers.map((s) => s.ID),
    ["jump", "target"],
  );
  state.exportQuery = "目标";
  assert.deepEqual(
    state.visibleServers.map((s) => s.ID),
    ["target"],
  );
  assert.equal(state.exportGroups[0].selected, 1);
  state.toggleExportGroup(state.exportGroups[0], true);
  assert.deepEqual([...state.selectedIDs].sort(), ["jump", "other", "target"]);
  state.toggleExportGroup(state.exportGroups[0], false);
  assert.deepEqual(state.selectedIDs, []);
  state.selectedIDs = ["target"];
  state.phrase = "test phrase 123";
  state.transferFile();
  await settle();
  assert.equal(exports.length, 0);
  assert.equal(results.length, 2);
  assert.equal(results[0][2], true);
  assert.match(results[1][1], /不一致/);
  state.repeated = state.phrase;
  state.transferFile();
  await settle();
  assert.deepEqual(exports, [[[], "test phrase 123", false, ["target"]]]);
  assert.equal(state.phrase, "");
  state.chooseTransfer("import");
  state.phrase = "test phrase 123";
  state.transferFile();
  await settle();
  assert.deepEqual(imports, [["test phrase 123", []]]);
  assert.equal(state.preview.Token, "encrypted");
  assert.equal(state.confirmed, false);
  assert.equal(state.phrase, "");
  assert.equal(calls.length, 1);
});
