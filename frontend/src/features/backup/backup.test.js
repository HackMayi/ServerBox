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
  const calls = [],
    events = [],
    servers = [{ ID: "fresh" }],
    commands = ["pwd"];
  globalThis.window = {
    go: {
      main: {
        App: {
          BackupHistory: async () => [],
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
    servers: [],
    commands: [],
    onRestored: (...args) => events.push(args),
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
});
