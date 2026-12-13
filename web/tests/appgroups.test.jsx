import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { edited, GroupsEditor, moved } from "../src/AppGroups.tsx";

const g = (id, name = "") => ({ id, name, label: name || id });

test("groups move up and down, but not past the ends", () => {
  const list = [g("home"), g("watch"), g("talk")];
  assert.deepEqual(moved(list, 1, -1).map((x) => x.id), ["watch", "home", "talk"]);
  assert.deepEqual(moved(list, 1, 1).map((x) => x.id), ["home", "talk", "watch"]);
  assert.equal(moved(list, 0, -1), list, "the first stays first");
  assert.equal(moved(list, 2, 1), list, "the last stays last");
});

test("save lights up only when something changed", () => {
  const saved = [g("home"), g("watch")];
  assert.equal(edited(saved, saved.slice()), false);
  assert.equal(edited(saved, [g("watch"), g("home")]), true, "reordered");
  assert.equal(edited(saved, [g("home", "House"), g("watch")]), true, "renamed");
  assert.equal(edited(saved, [g("home")]), true, "removed");
  assert.equal(edited(saved, [...saved, g("", "Kids")]), true, "added");
});

test("the editor offers adding and resetting", () => {
  const html = renderToStaticMarkup(
    <MantineProvider forceColorScheme="light">
      <GroupsEditor list={[g("home")]} setList={() => {}} changed={false} busy={false} onSave={() => {}} onReset={() => {}} />
    </MantineProvider>,
  );
  assert.ok(html.includes("Reset to defaults"));
  assert.ok(html.includes('aria-label="New group"'));
});
