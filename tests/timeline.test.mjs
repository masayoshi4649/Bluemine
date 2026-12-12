import assert from "node:assert/strict";
import test from "node:test";
import { dayKey, dayNumber, editDates } from "../internal/web/static/timeline.js";

/**
 * checkConversion は通算日数の基準日、うるう日、年の上下限を検証します。引数はありません。
 *
 * @function checkConversion
 * @returns {void} 返り値はありません。
 */
function checkConversion() {
  assert.equal(dayNumber("1970-01-01"), 0);
  assert.equal(dayKey(-1), "1969-12-31");
  for (const key of ["0001-01-01", "0099-12-31", "0100-01-01", "2000-02-29", "9999-12-31"]) {
    assert.equal(dayKey(dayNumber(key)), key);
  }
  assert.equal(dayKey(dayNumber("1900-02-28") + 1), "1900-03-01");
  assert.equal(dayKey(dayNumber("2000-02-28") + 1), "2000-02-29");
  assert.equal(dayNumber("2026-03-09") - dayNumber("2026-03-07"), 2);
  assert.equal(dayNumber("2026-11-02") - dayNumber("2026-10-31"), 2);
}

// ----------------------------------------

/**
 * checkMove は期間を保った移動と、元のチケットが変化しないことを検証します。引数はありません。
 *
 * @function checkMove
 * @returns {void} 返り値はありません。
 */
function checkMove() {
  const issue = Object.freeze({ id: 12, start: "2024-02-28", due: "2024-03-01" });
  assert.deepEqual(editDates(issue, "move", 1), { start: "2024-02-29", due: "2024-03-02" });
  assert.deepEqual(editDates(issue, "move", -60), { start: "2023-12-30", due: "2024-01-01" });
  assert.deepEqual(editDates(issue, "move", 0), { start: "2024-02-28", due: "2024-03-01" });
}

/**
 * checkResize は開始日と期日が互いを追い越さないことを検証します。引数はありません。
 *
 * @function checkResize
 * @returns {void} 返り値はありません。
 */
function checkResize() {
  const issue = { start: "2026-12-28", due: "2026-12-31" };
  assert.deepEqual(editDates(issue, "start", -2), { start: "2026-12-26", due: "2026-12-31" });
  assert.deepEqual(editDates(issue, "due", 1), { start: "2026-12-28", due: "2027-01-01" });
  assert.deepEqual(editDates(issue, "start", 20), { start: "2026-12-31", due: "2026-12-31" });
  assert.deepEqual(editDates(issue, "due", -20), { start: "2026-12-28", due: "2026-12-28" });
}

/**
 * checkPartial は片方または両方の日付が未設定の場合を検証します。引数はありません。
 *
 * @function checkPartial
 * @returns {void} 返り値はありません。
 */
function checkPartial() {
  const empty = { start: "", due: "" };
  const startOnly = { start: "2026-12-31", due: "" };
  const dueOnly = { start: "", due: "2027-01-01" };
  for (const mode of ["move", "start", "due"]) {
    assert.deepEqual(editDates(empty, mode, 1), empty);
    assert.deepEqual(editDates(startOnly, mode, 0), startOnly);
  }
  assert.deepEqual(editDates(startOnly, "move", 1), { start: "2027-01-01", due: "" });
  assert.deepEqual(editDates(dueOnly, "move", -1), { start: "", due: "2026-12-31" });
  assert.deepEqual(editDates(startOnly, "due", 1), { start: "2026-12-31", due: "2027-01-01" });
  assert.deepEqual(editDates(dueOnly, "start", -1), { start: "2026-12-31", due: "2027-01-01" });
  assert.deepEqual(editDates(startOnly, "start", -1), { start: "2026-12-30", due: "2026-12-31" });
  assert.deepEqual(editDates(dueOnly, "due", 1), { start: "2027-01-01", due: "2027-01-02" });
}

// ----------------------------------------

/**
 * checkLimits は期間の長さを保った移動と伸縮の上下限を検証します。引数はありません。
 *
 * @function checkLimits
 * @returns {void} 返り値はありません。
 */
function checkLimits() {
  const issue = { start: "1970-01-01", due: "1970-01-03" };
  const days = 4_000_000;
  assert.deepEqual(editDates(issue, "move", days), { start: "9999-12-29", due: "9999-12-31" });
  assert.deepEqual(editDates(issue, "move", -days), { start: "0001-01-01", due: "0001-01-03" });
  assert.deepEqual(editDates(issue, "start", -days), { start: "0001-01-01", due: "1970-01-03" });
  assert.deepEqual(editDates(issue, "due", days), { start: "1970-01-01", due: "9999-12-31" });
}

/**
 * checkInvalid は存在しない日付や不正な操作を拒否することを検証します。引数はありません。
 *
 * @function checkInvalid
 * @returns {void} 返り値はありません。
 */
function checkInvalid() {
  for (const key of ["", "0000-12-31", "10000-01-01", "2026-02-29", "2026-04-31", "2026-1-1"]) {
    assert.throws(() => dayNumber(key), RangeError);
  }
  for (const day of [0.5, NaN, dayNumber("0001-01-01") - 1, dayNumber("9999-12-31") + 1]) {
    assert.throws(() => dayKey(day), RangeError);
  }
  const issue = { start: "2026-01-01", due: "2026-01-02" };
  assert.throws(() => editDates(issue, "move", 0.5), RangeError);
  assert.throws(() => editDates(issue, "other", 1), RangeError);
  assert.throws(() => editDates({ start: issue.due, due: issue.start }, "move", 1), RangeError);
}

// ----------------------------------------

test("通算日数は年の境界とうるう日を正しく扱う", checkConversion);
test("期間を保って移動し元のチケットを変更しない", checkMove);
test("開始日と期日を逆転させずに伸縮する", checkResize);
test("未設定の日付を操作に応じて保持または補完する", checkPartial);
test("全体の移動と片側の変更を年の範囲内に収める", checkLimits);
test("不正な日付と操作を拒否する", checkInvalid);
