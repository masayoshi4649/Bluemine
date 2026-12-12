import assert from "node:assert/strict";
import test from "node:test";
import { indexTree, treeRows } from "../internal/web/static/tree.js";

// 子が親より先に届く場合や、同じ階層が番号順でない場合も検証します。
const issues = [
  { id: 4, parentId: 2, start: "", due: "2026-12-08", status: "done", minutes: 30 },
  { id: 6, parentId: 3, start: "2026-12-18", due: "", status: "done", minutes: 4 },
  { id: 3, parentId: 1, start: "", due: "", status: "todo", minutes: 20 },
  { id: 5, parentId: 2, start: "", due: "", status: "todo", minutes: 12 },
  { id: 2, parentId: 1, start: "2026-12-11", due: "2026-12-14", status: "done", minutes: 15 },
  { id: 7, parentId: 0, start: "", due: "", status: "todo", minutes: 0 },
  { id: 1, parentId: 0, start: "2026-12-01", due: "2026-12-31", status: "todo", minutes: 60 },
];

// ----------------------------------------

/**
 * testTotals は子孫の日程、進捗、作業時間で集計対象が異なることを確認します。引数はありません。
 *
 * @function testTotals
 * @returns {void} 返り値はありません。
 * @throws {AssertionError} 集計が期待と異なる場合。
 */
function testTotals() {
  const tree = indexTree(issues);
  for (const [id, start, due] of [
    [0, "2026-12-01", "2026-12-31"],
    [1, "2026-12-08", "2026-12-18"],
    [2, "2026-12-08", "2026-12-08"],
    [3, "2026-12-18", "2026-12-18"],
    [4, "", ""],
    [5, "", ""],
    [6, "", ""],
    [7, "", ""],
  ]) {
    const entry = tree.get(id);
    assert.deepEqual([entry.subStart, entry.subDue], [start, due], "日程の集計対象 #" + id);
  }
  const { count, done, minutes } = tree.get(1);
  assert.deepEqual([count, done, minutes], [5, 3, 141]);
  assert.equal(tree.get(2).minutes, 57);
  assert.equal(tree.get(0).count, issues.length);
  const empty = indexTree([]).get(0);
  assert.deepEqual([empty.subStart, empty.subDue], ["", ""]);
  const undated = indexTree(issues.map(issue => ({ ...issue, start: "", due: "" })));
  for (const entry of undated.values()) assert.deepEqual([entry.subStart, entry.subDue], ["", ""]);
}

/**
 * testFilter は絞り込み時の経路、並び順、全子孫の集計維持を確認します。引数はありません。
 *
 * @function testFilter
 * @returns {void} 返り値はありません。
 * @throws {AssertionError} 表示対象、順序または集計が期待と異なる場合。
 */
function testFilter() {
  const tree = indexTree(issues);
  const found = [4, 1, 7, 3].map(id => tree.get(id).issue);
  const rows = treeRows(tree, found, new Set());
  assert.deepEqual(rows.map(row => [row.issue.id, row.depth, row.matched, row.expandable]), [
    [7, 0, true, false],
    [1, 0, true, true],
    [3, 1, true, false],
    [2, 1, false, true],
    [4, 2, true, false],
  ]);
  assert.equal(rows[1].subDue, "2026-12-18");
  assert.equal(rows[1].minutes, 141);
  assert.equal(rows[3].count, 2);
  assert.deepEqual(treeRows(tree, [], new Set()), []);
  assert.deepEqual(treeRows(tree, issues, new Set()).map(row => row.issue.id), [7, 1, 3, 6, 2, 4, 5]);
}

/**
 * testFold は上位の枝を再展開しても下位の折りたたみ位置が維持されることを確認します。引数はありません。
 *
 * @function testFold
 * @returns {void} 返り値はありません。
 * @throws {AssertionError} 展開可否または表示行が期待と異なる場合。
 */
function testFold() {
  const tree = indexTree(issues);
  const folded = new Set([1, 2]);
  const rows = treeRows(tree, issues, folded);
  assert.deepEqual(rows.map(row => row.issue.id), [7, 1]);
  assert.equal(rows[1].expandable, true);
  folded.delete(1);
  assert.deepEqual(treeRows(tree, issues, folded).map(row => row.issue.id), [7, 1, 3, 6, 2]);
  const filtered = treeRows(tree, [tree.get(4).issue], folded);
  assert.deepEqual(filtered.map(row => [row.issue.id, row.matched, row.expandable]), [
    [1, false, true], [2, false, true],
  ]);
  assert.deepEqual(treeRows(tree, issues, new Set()).map(row => row.issue.id), [7, 1, 3, 6, 2, 4, 5]);
}

/**
 * testDepth は深い階層でも再帰の上限に依存せず集計、検索、折りたたみができることを確認します。引数はありません。
 *
 * @function testDepth
 * @returns {void} 返り値はありません。
 * @throws {AssertionError} 最下層の情報が反映されない場合。
 */
function testDepth() {
  const size = 20_000;
  const chain = [];
  for (let id = size; id > 0; id--) {
    chain.push({ id, parentId: id - 1, status: "done", minutes: 1, start: "", due: id === size ? "2027-01-01" : "" });
  }
  const tree = indexTree(chain);
  const root = tree.get(0);
  assert.deepEqual([root.count, root.done, root.minutes], [size, size, size]);
  assert.equal(tree.get(1).subStart, "2027-01-01");
  assert.equal(root.subDue, "2027-01-01");
  const rows = treeRows(tree, [chain[0]], new Set());
  assert.equal(rows.length, size);
  assert.equal(rows.at(-1).depth, size - 1);
  assert.equal(rows.at(-1).matched, true);
  assert.equal(treeRows(tree, chain, new Set([3])).length, 3);
}

// ----------------------------------------

test("親自身を除く日程と進捗、親自身を含む作業時間を集計する", testTotals);
test("検索に一致したチケットと上位の経路だけを親子順で表示する", testFilter);
test("上位を展開しても下位の折りたたみを保つ", testFold);
test("2 万階層を末端から集計し、検索と折りたたみを反映する", testDepth);
