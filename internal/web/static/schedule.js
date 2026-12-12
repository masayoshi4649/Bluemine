/**
 * @typedef {{id: number, title: string, start: string, due: string}} Issue
 * チケットのうち日程表示に使う項目です。日付は年月日、未設定は空文字列です。
 *
 * @typedef {{key: string, day: number, weekday: number, className: string, label: string}} PlanDay
 * カレンダーとガントチャートで共有する日付と表示用の属性です。
 */

const weekdays = ["日", "月", "火", "水", "木", "金", "土"];
let month = new Date(dateKey(new Date()).slice(0, 7) + "-01T00:00:00Z");

// ----------------------------------------

/**
 * element は文字列をテキストとして表示する要素を作ります。
 *
 * @function element
 * @param {string} tag - 要素名。
 * @param {string} className - 表示用のクラス名。
 * @param {string|number} [text] - 表示内容。
 * @returns {HTMLElement} 作成した要素。
 */
function element(tag, className, text = "") {
  const node = document.createElement(tag);
  node.className = className;
  node.textContent = text;
  return node;
}

/**
 * dateKey はブラウザーの現地日付をチケットと同じ形式に整えます。
 *
 * @function dateKey
 * @param {Date} date - 表示する日付。
 * @returns {string} 年月日をハイフンでつないだ文字列。
 */
function dateKey(date) {
  return String(date.getFullYear()).padStart(4, "0") + "-" +
    String(date.getMonth() + 1).padStart(2, "0") + "-" +
    String(date.getDate()).padStart(2, "0");
}

// ----------------------------------------

/**
 * calendar は日曜始まりの月間表を作り、同日開始・終了の予定は一つにまとめます。
 *
 * @function calendar
 * @param {PlanDay[]} days - 表示月の全日付。
 * @param {Issue[]} issues - 当月に開始日または期日があるチケット。
 * @param {(id: number) => void} openIssue - 詳細画面を開く関数。
 * @returns {HTMLTableElement} 月間カレンダー。
 */
function calendar(days, issues, openIssue) {
  const table = element("table", "table is-fullwidth is-bordered is-size-7 plan-calendar");
  const header = table.createTHead().insertRow();
  for (const [index, day] of weekdays.entries()) {
    const color = index === 0 ? "has-text-danger-on-scheme" : index === 6 ? "has-text-link-on-scheme" : "";
    const label = element("th", "has-text-centered scheme-ter " + color, day);
    label.scope = "col";
    header.append(label);
  }
  const body = table.createTBody();
  const cells = new Map();
  let row = body.insertRow();
  for (let i = 0; i < days[0].weekday; i++) {
    row.insertCell().className = "scheme-ter";
  }
  for (const { key, day, weekday, className } of days) {
    if (row.cells.length === 7) row = body.insertRow();
    const cell = row.insertCell();
    cell.className = className;
    const today = cell.classList.contains("plan-today");
    const number = element("time", today ? "tag is-link is-rounded" : "has-text-weight-semibold px-1", day);
    if (today) number.setAttribute("aria-current", "date");
    number.dateTime = key;
    number.setAttribute("aria-label", key + " " + weekdays[weekday] + "曜日");
    cell.append(number);
    cells.set(key, cell);
  }
  while (row.cells.length < 7) row.insertCell().className = "scheme-ter";

  // ----------------------------------------

  for (const issue of issues) {
    for (const key of new Set([issue.start, issue.due])) {
      if (!cells.has(key)) continue;
      const type = issue.start === issue.due ? "開始・期日" : key === issue.start ? "開始" : "期日";
      const title = "#" + issue.id + " " + issue.title;
      const color = key === issue.due ? "is-warning" : "is-link";
      const button = element("button", "button is-small is-fullwidth is-soft is-justify-content-flex-start px-1 mt-1 plan-event " + color);
      button.type = "button";
      button.title = key + " " + type + " " + title;
      button.setAttribute("aria-label", button.title);
      button.append(element("span", "is-flex-shrink-0 has-text-weight-semibold mr-1", type), element("span", "clip", title));
      button.addEventListener("click", () => openIssue(issue.id));
      cells.get(key).append(button);
    }
  }
  return table;
}

// ----------------------------------------

/**
 * planDays はカレンダーとガントチャートの表示開始月を共有し、必要な月数分の日付を列挙します。
 *
 * @function planDays
 * @param {number|string} [step] - 移動する月数。0 は今月、YYYY-MM は指定月、省略時は現在の表示月。
 * @param {number} [months] - 表示する月数。省略時は 1 か月。
 * @returns {PlanDay[]} 開始月の初日から最終月の末日までの日付。
 */
export function planDays(step, months = 1) {
  // 「今日」は端末の現地日付で決め、日付の列は時差変更で暦日が欠けないよう UTC で数えます。
  const today = dateKey(new Date());
  if (step === 0) step = today.slice(0, 7);
  if (typeof step === "string") month = new Date(step + "-01T00:00:00Z");
  else if (step) month.setUTCMonth(month.getUTCMonth() + step);
  if (month.getUTCFullYear() < 1) month.setUTCFullYear(1, 0, 1);
  const end = new Date(month);
  end.setUTCMonth(end.getUTCMonth() + months);
  if (end.getUTCFullYear() > 9999) {
    end.setUTCFullYear(10000, 0, 1);
    month.setUTCFullYear(9999, 12 - months, 1);
  }

  // ----------------------------------------

  const days = [];
  for (const date = new Date(month); date < end; date.setUTCDate(date.getUTCDate() + 1)) {
    const key = date.toISOString().slice(0, 10);
    const weekday = date.getUTCDay();
    let className = weekday === 0 ? "plan-sun" : weekday === 6 ? "plan-sat" : "";
    if (key === today) className += " plan-today";
    days.push({ key, day: date.getUTCDate(), weekday, className, label: weekdays[weekday] });
  }
  return days;
}

// ----------------------------------------

/**
 * monthNavigation はカレンダーとガントチャートで共通の月移動ボタンを作ります。
 *
 * @function monthNavigation
 * @param {(step: number) => void} move - 月を移動して再描画する関数。前月は -1、今月は 0、翌月は 1。
 * @returns {HTMLElement} 月の移動先を選ぶボタン群。
 */
export function monthNavigation(move) {
  const navigation = element("div", "buttons has-addons are-small mb-0");
  navigation.setAttribute("role", "group");
  navigation.setAttribute("aria-label", "表示月の移動");
  for (const [label, step] of [["前月", -1], ["今日", 0], ["翌月", 1]]) {
    const button = element("button", "button plan-switch", label);
    button.type = "button";
    button.addEventListener("click", () => move(step));
    navigation.append(button);
  }
  return navigation;
}

/**
 * renderCalendar は絞り込み済みのチケットを月間カレンダーに表示します。
 *
 * @function renderCalendar
 * @param {HTMLElement} root - カレンダーを置く領域。
 * @param {Issue[]} issues - 表示対象のチケット。
 * @param {(id: number) => void} openIssue - 詳細画面を開く関数。
 * @returns {void} 返り値はありません。
 */
export function renderCalendar(root, issues, openIssue) {
  const panel = element("section", "box p-0 plan-panel");
  const toolbar = element("div", "is-flex is-flex-wrap-wrap is-align-items-center is-gap-1.5 p-3");
  const heading = element("h2", "title is-6 mb-0");
  heading.setAttribute("aria-live", "polite");
  const scroll = element("div", "table-container is-relative mb-0");
  scroll.tabIndex = 0;
  scroll.setAttribute("role", "region");
  const empty = element("p", "has-text-centered has-text-text is-size-7 p-4", "この月に開始日または期日があるチケットはありません。");

  /**
   * displayMonth は月の切り替えに合わせて見出しと表を更新します。
   *
   * @function displayMonth
   * @param {number} [step] - 前月は -1、今月は 0、翌月は 1。省略時は表示月を維持します。
   * @returns {void} 返り値はありません。
   */
  function displayMonth(step) {
    const days = planDays(step);
    const first = days[0].key;
    const last = days.at(-1).key;
    const visible = issues.filter(({ start, due }) =>
      (first <= start && start <= last) || (first <= due && due <= last));
    const title = month.getUTCFullYear() + "年" + (month.getUTCMonth() + 1) + "月";
    heading.textContent = title;
    heading.append(element("span", "tag is-link is-soft ml-3", visible.length + "件"));
    scroll.setAttribute("aria-label", title + "のカレンダー");
    scroll.replaceChildren(calendar(days, visible, openIssue));
    empty.hidden = visible.length > 0;

    if (step === 0 && scroll.scrollWidth > scroll.clientWidth) {
      const cell = scroll.querySelector(".plan-today");
      scroll.scrollLeft = cell.offsetLeft + (cell.offsetWidth - scroll.clientWidth) / 2;
    }
  }

  // ----------------------------------------

  toolbar.append(heading, monthNavigation(displayMonth));
  panel.append(toolbar, scroll, empty);
  root.replaceChildren(panel);
  displayMonth();
}
