"use strict";

// 初回描画の前にテーマを反映します。指定がなければ Bulma が OS の変更に自動で追従します。
const themeKey = "bluemine.theme";

/**
 * applyTheme はブラウザーに保存した選択を Bulma のテーマ属性と設定欄へ反映します。
 *
 * @function applyTheme
 * @param {string|null} value - light はライト、dark はダーク、その他はシステムに従います。
 * @returns {void} 返り値はありません。
 */
function applyTheme(value) {
  const root = document.documentElement;
  if (value === "light" || value === "dark") root.dataset.theme = value;
  else delete root.dataset.theme;
  const select = document.querySelector("#theme");
  if (select) select.value = root.dataset.theme || "system";
}

try {
  applyTheme(localStorage.getItem(themeKey));
} catch {
  applyTheme(null);
}

// ----------------------------------------

/**
 * bindTheme は個人設定の選択値を変更時に保存し、他のタブでの変更も反映します。引数はありません。
 *
 * @function bindTheme
 * @returns {void} 返り値はありません。
 */
function bindTheme() {
  window.addEventListener("storage", event => {
    if (event.key === themeKey || event.key === null) applyTheme(event.newValue);
  });

  // ----------------------------------------

  const select = document.querySelector("#theme");
  if (!select) return;
  const warning = document.querySelector("#theme-warning");
  select.value = document.documentElement.dataset.theme || "system";
  select.onchange = () => {
    applyTheme(select.value);
    try {
      if (select.value === "system") localStorage.removeItem(themeKey);
      else localStorage.setItem(themeKey, select.value);
      warning.hidden = true;
    } catch {
      warning.hidden = false;
    }
  };
}

document.addEventListener("DOMContentLoaded", bindTheme);
