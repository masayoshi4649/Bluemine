import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { runInNewContext } from "node:vm";

const script = readFileSync(new URL("../internal/web/static/theme.js", import.meta.url), "utf8");

/**
 * loadTheme は初回描画時のテーマ処理を模擬したブラウザー環境で実行します。
 *
 * @function loadTheme
 * @param {Storage|null} storage - 設定の保存先。保存を禁止した環境では null。
 * @param {boolean} [hasSettings=true] - 個人設定を持たないページでは false。
 * @returns {{dataset:object,select:object|null,warning:object|null,events:EventTarget}} 属性、選択欄、警告欄、タブ間の通知先。
 */
function loadTheme(storage, hasSettings = true) {
  const events = new EventTarget();
  const document = new EventTarget();
  const dataset = {};
  const select = hasSettings ? {} : null;
  const warning = hasSettings ? { hidden: true } : null;
  document.documentElement = { dataset };
  document.querySelector = id => id === "#theme" ? select : warning;
  runInNewContext(script, { window: events, document, localStorage: storage });
  document.dispatchEvent(new Event("DOMContentLoaded"));
  return { dataset, select, warning, events };
}

// ----------------------------------------

/**
 * testSystemTheme は既定値と手動指定、別タブからの解除を確認します。引数はありません。
 *
 * @function testSystemTheme
 * @returns {void} 返り値はありません。
 * @throws {AssertionError} テーマ属性、保存値、選択欄のいずれかが期待と異なる場合。
 */
function testSystemTheme() {
  const data = new Map();
  const storage = {
    getItem: key => data.get(key) ?? null,
    setItem: (key, value) => data.set(key, value),
    removeItem: key => data.delete(key),
  };
  const { dataset, select, events } = loadTheme(storage);
  assert.equal(dataset.theme, undefined);
  assert.equal(select.value, "system");
  for (const preference of ["dark", "light"]) {
    select.value = preference;
    select.onchange();
    assert.equal(dataset.theme, preference);
    assert.equal(loadTheme(storage).select.value, preference);
  }
  select.value = "system";
  select.onchange();
  assert.equal(dataset.theme, undefined);
  assert.equal(data.size, 0);

  // ----------------------------------------

  events.dispatchEvent(Object.assign(new Event("storage"), { key: "bluemine.theme", newValue: "dark" }));
  assert.equal(select.value, "dark");
  events.dispatchEvent(Object.assign(new Event("storage"), { key: "bluemine.theme", newValue: null }));
  assert.equal(select.value, "system");
  assert.equal(dataset.theme, undefined);
}

/**
 * testUnavailableStorage は保存できなくても配色を切り替えられることを確認します。引数はありません。
 *
 * @function testUnavailableStorage
 * @returns {void} 返り値はありません。
 * @throws {AssertionError} 設定の反映または警告表示に失敗した場合。
 */
function testUnavailableStorage() {
  const { dataset, select, warning } = loadTheme(null);
  assert.equal(select.value, "system");
  select.value = "dark";
  select.onchange();
  assert.equal(dataset.theme, "dark");
  assert.equal(warning.hidden, false);
}

/**
 * testOSSTheme は選択欄のない OSS 一覧でも配色を同期できることを確認します。引数はありません。
 *
 * @function testOSSTheme
 * @returns {void} 返り値はありません。
 * @throws {AssertionError} 保存した設定または別タブからの変更が反映されなかった場合。
 */
function testOSSTheme() {
  const { dataset, events } = loadTheme({ getItem: () => "dark" }, false);
  assert.equal(dataset.theme, "dark");
  events.dispatchEvent(Object.assign(new Event("storage"), { key: "bluemine.theme", newValue: null }));
  assert.equal(dataset.theme, undefined);
}

test("表示テーマはシステムに従い、選択した配色を再読込と別タブにも反映する", testSystemTheme);
test("設定の保存を禁止していてもその場で配色を切り替えられる", testUnavailableStorage);
test("OSS 一覧にも保存済みの配色と別タブでの設定解除を反映する", testOSSTheme);
