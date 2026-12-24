import test from "node:test";
import assert from "node:assert/strict";
import {
  directoryCommand,
  reportDirectory,
  visibleSessions,
} from "./workspace.js";

test("OSC 7 handles escaped directories and rejects control characters", () => {
  assert.equal(
    reportDirectory("file://node/home/dev/hello%20world%25"),
    "/home/dev/hello world%",
  );
  assert.equal(reportDirectory("file:///项目"), "/项目");
  for (const bad of [
    "file:///x%0D",
    "file:///x%00",
    "file:///x%",
    "https://bad/path",
  ])
    assert.equal(reportDirectory(bad), undefined);
});
test("cd only fills one quoted command", () => {
  assert.equal(
    directoryCommand("/tmp/it's $PATH"),
    "cd -- '/tmp/it'\\''s $PATH'",
  );
  assert.throws(() => directoryCommand("/tmp/\nnext"));
  assert.throws(() => directoryCommand("relative"));
});
test("switching layouts preserves the selected session and drops closed tabs", () => {
  const ids = ["a", "b", "c", "d", "e"];
  assert.deepEqual(visibleSessions(ids, "c", ["a", "c"], 1), ["c"]);
  assert.deepEqual(visibleSessions(ids, "c", ["a", "c"], 4), [
    "a",
    "c",
    "b",
    "d",
  ]);
  assert.deepEqual(visibleSessions(ids, "e", ["a", "b"], 2), ["a", "e"]);
  assert.deepEqual(visibleSessions(ids, "c", ["closed", "c"], 2), ["c", "a"]);
  assert.deepEqual(visibleSessions([], "", ["a"], 1), []);
});
