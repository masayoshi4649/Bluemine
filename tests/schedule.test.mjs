import assert from "node:assert/strict";
import test from "node:test";
import { planDays } from "../internal/web/static/schedule.js";
import { dayNumber } from "../internal/web/static/timeline.js";

/**
 * testScale は画面の列とドラッグ時の日付が異なる時間帯でも一致することを確認します。引数はありません。
 *
 * @function testScale
 * @returns {void} 返り値はありません。
 * @throws {AssertionError} 表示期間か日付の並びに欠落がある場合。
 */
function testScale() {
  const days = planDays("2011-12", 3);
  assert.equal(days.length, 91);
  assert.equal(days.at(-1).key, "2012-02-29");
  const first = dayNumber(days[0].key);
  for (const [n, day] of days.entries()) assert.equal(dayNumber(day.key) - first, n);
  assert.equal(planDays(1)[0].key, "2012-01-01");
  assert.equal(planDays()[0].key, "2012-01-01");
  assert.equal(planDays(-1)[0].key, "2011-12-01");
}

// ----------------------------------------

/**
 * testBoundary は年月の移動時に保存可能な範囲の外へ出ないことを検証します。引数はありません。
 *
 * @function testBoundary
 * @returns {void} 返り値はありません。
 * @throws {AssertionError} 開始月か最終日が年の境界を超える場合。
 */
function testBoundary() {
  planDays("0001-01");
  assert.equal(planDays(-1)[0].key, "0001-01-01");
  const end = planDays("9999-12", 6);
  assert.equal(end[0].key, "9999-07-01");
  assert.equal(end.at(-1).key, "9999-12-31");
  assert.equal(planDays(1, 6).at(-1).key, "9999-12-31");
}

test("ガントの目盛りと日程の移動量が一致し、カレンダーと表示月を共有する", testScale);
test("年月を移動しても 0001 年から 9999 年に収める", testBoundary);
