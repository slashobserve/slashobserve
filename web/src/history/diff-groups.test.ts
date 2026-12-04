import { describe, expect, it } from "vitest"

import { groupChanges, panelTitles, type DiffChange } from "./diff-groups"

const titles = {
  from: new Map([
    ["p1", "Old CPU"],
    ["gone", "Gone"],
  ]),
  to: new Map([
    ["p2", "Errors"],
    ["p1", "CPU"],
  ]),
}

function fields(changes: DiffChange[]) {
  return groupChanges(changes, titles).map(({ key, label, changes: list }) => ({
    key,
    label,
    fields: list.map(({ field }) => field),
  }))
}

describe("panel titles", () => {
  it("reads titles from nested panels, using the id when a title is missing", () => {
    expect(
      panelTitles({
        panels: [
          null,
          { id: "a", title: "A" },
          { id: 2, title: "number id" },
          { title: "no id" },
          { id: "row", panels: [{ id: "b" }, { id: "c", title: 3 }] },
        ],
      })
    ).toEqual(
      new Map([
        ["a", "A"],
        ["row", "row"],
        ["b", "b"],
        ["c", "c"],
      ])
    )
  })

  it.each<[unknown]>([[null], ["spec"], [{}], [{ panels: {} }]])(
    "reads no titles from %j",
    (spec) => {
      expect(panelTitles(spec).size).toBe(0)
    }
  )
})

describe("group changes", () => {
  it("puts dashboard settings first, panels in their new order, removed panels, then variables", () => {
    expect(
      fields([
        { op: "replace", path: "/variables/env/default", from: "a", to: "b" },
        { op: "remove", path: "/panels/gone" },
        { op: "replace", path: "/panels/p1/title" },
        { op: "replace", path: "/panels/p2/gridPos/w" },
        { op: "replace", path: "/panels/p2/gridPos/h" },
        { op: "replace", path: "/time/from" },
        { op: "add", path: "/variables/env/label" },
        { op: "add", path: "/panels/new/type" },
      ])
    ).toEqual([
      { key: "dashboard", label: "Dashboard settings", fields: ["time.from"] },
      {
        key: "panel:p2",
        label: 'Panel "Errors"',
        fields: ["gridPos.w", "gridPos.h"],
      },
      { key: "panel:p1", label: 'Panel "CPU"', fields: ["title"] },
      { key: "panel:gone", label: 'Panel "Gone"', fields: [""] },
      { key: "panel:new", label: 'Panel "new"', fields: ["type"] },
      {
        key: "variable:env",
        label: 'Variable "env"',
        fields: ["default", "label"],
      },
    ])
  })

  it("names whole-dashboard and top-level order changes", () => {
    expect(
      fields([
        { op: "replace", path: "" },
        { op: "reorder", path: "/panels" },
        { op: "reorder", path: "/variables" },
        { op: "reorder", path: "/tags" },
        { op: "replace", path: "/variables" },
        { op: "replace", path: "/a~1b/c~0d" },
      ])[0]?.fields
    ).toEqual([
      "whole dashboard",
      "panel order",
      "variable order",
      "tags",
      "variables",
      "a/b.c~d",
    ])
  })

  it("groups a nested panel's change under the innermost panel", () => {
    expect(
      fields([{ op: "replace", path: "/panels/row/panels/p1/title" }])
    ).toEqual([{ key: "panel:p1", label: 'Panel "CPU"', fields: ["title"] }])
  })

  it.each<[DiffChange["op"], string, string]>([
    ["reorder", "/panels/p1/queries", "query order"],
    ["reorder", "/panels/p1/overrides", "override order"],
    ["reorder", "/panels/p1/panels", "panel order"],
    ["reorder", "/panels/p1/links", "links"],
    ["reorder", "/panels/p1/toString", "toString"],
    ["replace", "/panels/p1/queries", "queries"],
    ["reorder", "/panels/p1/queries/A/x", "queries.A.x"],
    [
      "replace",
      "/panels/p1/overrides/field:cpu/unit",
      'override field "cpu" > unit',
    ],
    ["add", "/panels/p1/overrides/regex:a:b", 'override regex "a:b"'],
    ["add", "/panels/p1/overrides/plain", "overrides.plain"],
    ["add", "/panels/p1/overrides", "overrides"],
  ])("names a %s of %s as %s", (op, path, field) => {
    expect(fields([{ op, path }])[0]?.fields).toEqual([field])
  })

  it("keeps the values a change carries and has no groups without changes", () => {
    expect(
      groupChanges(
        [{ op: "replace", path: "/title", from: "a", to: "b" }],
        titles
      )[0]?.changes
    ).toEqual([{ op: "replace", field: "title", from: "a", to: "b" }])
    expect(groupChanges([], titles)).toEqual([])
  })
})
