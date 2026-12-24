import test from "node:test";
import assert from "node:assert/strict";
import { api, createClient } from "./client.ts";

test("cached API methods resolve the current backend and preserve this and arguments", async () => {
  const calls = [];
  const first = {
    name: "first",
    Save(...args) {
      calls.push([this, args]);
      return Promise.resolve(this.name);
    },
  };
  const second = { ...first, name: "second" };
  let current = first;
  let resolutions = 0;
  const client = createClient(() => {
    resolutions++;
    return current;
  });
  const save = client.Save;
  assert.equal(resolutions, 0);
  const servers = [{ ID: "server" }];
  assert.equal(await save(servers), "first");
  current = second;
  assert.equal(await save(servers), "second");
  assert.equal(resolutions, 2);
  assert.deepEqual(calls, [
    [first, [servers]],
    [second, [servers]],
  ]);
});

test("missing API methods reject and can become available on the same proxy", async () => {
  let current = {};
  const client = createClient(() => current);
  const servers = client.Servers;
  await assert.rejects(servers(), /Wails API unavailable: Servers/);
  current = { Servers: () => Promise.resolve([]) };
  assert.deepEqual(await servers(), []);
});

test("resolver errors and synchronous backend errors propagate unchanged", () => {
  const failure = new Error("resolver failed");
  const client = createClient(() => {
    throw failure;
  });
  assert.throws(
    () => client.Servers(),
    (error) => error === failure,
  );
  const backendFailure = new Error("backend failed");
  const backend = createClient(() => ({
    Save() {
      throw backendFailure;
    },
  }));
  assert.throws(
    () => backend.Save([]),
    (error) => error === backendFailure,
  );
});

test("backend promise rejection propagates unchanged", async () => {
  const failure = new Error("save failed");
  const client = createClient(() => ({ Save: () => Promise.reject(failure) }));
  await assert.rejects(client.Save([]), (error) => error === failure);
});

test("default API resolves the current Wails bridge and reports missing bridges", async () => {
  const descriptor = Object.getOwnPropertyDescriptor(globalThis, "window");
  try {
    Object.defineProperty(globalThis, "window", {
      configurable: true,
      writable: true,
      value: undefined,
    });
    const servers = api.Servers;
    assert.throws(() => servers(), /Wails bridge unavailable/);
    globalThis.window = {
      go: { main: { App: { Servers: () => Promise.resolve(["first"]) } } },
    };
    assert.deepEqual(await servers(), ["first"]);
    globalThis.window.go.main.App = {
      Servers: () => Promise.resolve(["second"]),
    };
    assert.deepEqual(await servers(), ["second"]);
  } finally {
    if (descriptor) Object.defineProperty(globalThis, "window", descriptor);
    else delete globalThis.window;
  }
});
