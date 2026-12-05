import assert from "node:assert/strict";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { App } from "../src/App";
import { Result } from "../src/Result";

test("App renders the add form and empty state", () => {
  const html = renderToStaticMarkup(<App />);
  assert.match(html, /Magnet link/);
  assert.match(html, /Nothing inspected yet/);
});

test("Result escapes untrusted names and lists files", () => {
  const html = renderToStaticMarkup(
    <Result data={{ name: "<script>x</script>", trackers: [], rejectedTrackers: 2, files: [{ index: 0, path: "a/b.mp4", size: 2048 }] }} />,
  );
  assert.doesNotMatch(html, /<script>/);
  assert.match(html, /a\/b\.mp4/);
  assert.match(html, /2\.0 KB/);
  assert.match(html, /2 blocked or skipped/);
});

test("Result explains the missing magnet file list", () => {
  const html = renderToStaticMarkup(<Result data={{ trackers: [], rejectedTrackers: 0 }} />);
  assert.match(html, /doesn&#x27;t include a file list/);
});
