import { renderCalendar } from "./schedule.js";

export const views = {
  board: "ボード", list: "チケット一覧", tree: "チケット階層", calendar: "カレンダー", gantt: "ガントチャート", chart: "集計",
};
export const kinds = { task: "タスク", feature: "機能", bug: "バグ" };
export const statuses = { todo: "未着手", doing: "進行中", review: "レビュー中", done: "完了" };
export const priorities = { low: "低", normal: "通常", high: "高", urgent: "緊急" };
const kindColors = { task: "is-link", feature: "is-info", bug: "is-danger" };
const statusColors = { todo: "", doing: "is-link", review: "is-warning", done: "is-success" };
const priorityColors = { low: "has-text-info-on-scheme", normal: "has-text-text", high: "has-text-warning-on-scheme", urgent: "has-text-danger-on-scheme" };
const avatarColors = ["is-link", "is-primary", "is-warning", "is-success", "is-danger", "is-info"];
const iconText = "icon-text is-align-items-center is-flex-wrap-nowrap";

// ----------------------------------------

/**
 * 文字列をマークアップとして解釈せず、子要素と一緒に配置します。
 *
 * @function node
 * @param {string} tag - 要素名。
 * @param {string} cls - 表示用のクラス。
 * @param {...(Node|string|number)} children - 配置する内容。
 * @returns {HTMLElement} 作成した要素。
 */
export function node(tag, cls, ...children) {
  const el = document.createElement(tag);
  el.className = cls;
  el.append(...children);
  return el;
}

/**
 * 同梱の図形を参照するアイコンを作ります。
 *
 * @function icon
 * @param {string} name - 図形名。
 * @returns {SVGElement} 装飾用の図形。
 */
export function icon(name) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  const use = document.createElementNS(svg.namespaceURI, "use");
  svg.setAttribute("class", "icon");
  svg.setAttribute("aria-hidden", "true");
  use.setAttribute("href", "/icons.svg#" + name);
  svg.append(use);
  return svg;
}

/**
 * 名前に対応する目印を作ります。
 *
 * @function avatar
 * @param {string} name - 表示名。
 * @returns {HTMLElement} 頭文字、または担当者がいないことを示す図形。
 */
export function avatar(name) {
  const initial = Array.from(name)[0];
  const color = initial ? avatarColors[name.codePointAt(0) % avatarColors.length] : "";
  const el = node("span", "tag is-rounded is-soft is-flex-shrink-0 has-text-weight-semibold px-2 " + color, initial || icon("user"));
  el.title = name || "未割り当て";
  return el;
}

/**
 * 分数を時間と分の表記に整えます。
 *
 * @function duration
 * @param {number} minutes - 合計分数。
 * @returns {string} 表示用の作業時間。
 */
export function duration(minutes) {
  if (minutes < 60) return minutes + "分";
  return Math.floor(minutes / 60) + "時間" + (minutes % 60 ? minutes % 60 + "分" : "");
}

/**
 * 端末の今日の日付と比較し、未完了で期日を過ぎたチケットを判定します。
 *
 * @function overdue
 * @param {object} issue - チケット。
 * @returns {boolean} 期限を超過している場合は真。
 */
export function overdue(issue) {
  const now = new Date();
  const today = new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0, 10);
  return Boolean(issue.due && issue.status !== "done" && issue.due < today);
}

// ----------------------------------------

/**
 * kindLabel は種別を色と図形で区別します。
 *
 * @function kindLabel
 * @param {string} kind - 種別。
 * @param {boolean} [compact] - 図形だけを表示する場合は真。省略時は種別名も表示します。
 * @returns {HTMLElement} 種別の表示。
 */
export function kindLabel(kind, compact = false) {
  const label = node("span", "tag is-soft " + kindColors[kind], icon(kind));
  if (compact) {
    label.title = kinds[kind];
    label.setAttribute("aria-label", kinds[kind]);
  } else {
    label.append(node("span", "", kinds[kind]));
  }
  return label;
}

/**
 * statusLabel は各画面で同じ配色の状態タグを作ります。
 *
 * @function statusLabel
 * @param {string} status - チケットの状態。
 * @returns {HTMLElement} 状態名のタグ。
 */
export function statusLabel(status) {
  return node("span", "tag is-soft has-text-weight-semibold " + statusColors[status], statuses[status]);
}

/**
 * priorityLabel は優先度を文字と図形で示します。
 *
 * @function priorityLabel
 * @param {string} priority - 優先度。
 * @returns {HTMLElement} 優先度の表示。
 */
function priorityLabel(priority) {
  const label = node("span", iconText + " has-text-weight-medium " + priorityColors[priority],
    icon(priority), node("span", "", priorities[priority]));
  label.title = "優先度 " + priorities[priority];
  return label;
}

/**
 * owner はボードと一覧で、個人とグループを区別した担当者名を表示します。
 *
 * @function owner
 * @param {object} issue - 担当者を表示するチケット。
 * @returns {HTMLElement} 担当者名と目印。担当がなければ未割り当ての表示。
 */
function owner(issue) {
  const group = issue.assigneeGroupId > 0;
  const name = group ? (issue.assigneeGroupName || "#" + issue.assigneeGroupId)
    : issue.assignee || "未割り当て";
  const mark = group ? node("span", "tag is-info is-soft is-rounded is-flex-shrink-0 px-2", icon("folder")) : avatar(issue.assignee);
  const label = node("span", "owner is-inline-flex is-align-items-center is-gap-0.5", mark, node("span", "clip", name));
  label.title = group ? "グループ　" + name : name;
  if (group) mark.setAttribute("aria-label", "グループ");
  return label;
}

/**
 * card はボードから詳細を開くカードを作り、移動できる場合にだけドラッグを有効にします。
 *
 * @function card
 * @param {object} issue - チケット。
 * @param {Function} open - 詳細を表示する関数。
 * @param {boolean} movable - 状態を変更できる場合は真。
 * @returns {HTMLButtonElement} チケットのカード。
 */
function card(issue, open, movable) {
  const line = "is-flex is-align-items-center is-flex-wrap-wrap is-gap-1 is-size-7 has-text-text";
  const top = node("span", line, kindLabel(issue.kind), "#" + issue.id);
  if (issue.parentId) top.append(node("span", "", "親 #" + issue.parentId));
  const priority = priorityLabel(issue.priority);
  priority.classList.add("ml-auto");
  top.append(priority);
  const bottom = node("span", line);
  if (issue.due) {
    const date = node("span", iconText, icon("calendar"), node("span", "", issue.due.slice(5).replace("-", "/")));
    if (overdue(issue)) date.classList.add("has-text-danger-on-scheme", "has-text-weight-semibold");
    date.title = "期日 " + issue.due;
    bottom.append(date);
  }
  if (issue.checks.length) {
    const done = issue.checks.filter(check => check.done).length;
    bottom.append(node("span", iconText, icon("task"), node("span", "", done + "/" + issue.checks.length)));
  }
  const assigned = owner(issue);
  assigned.classList.add("ml-auto");
  bottom.append(assigned);
  const title = node("strong", "is-block my-3 has-text-weight-semibold", issue.title);
  const button = node("button", "card mb-0 has-text-left", node("span", "card-content is-block p-3", top, title, bottom));
  button.onclick = () => open(issue.id);
  button.draggable = movable;
  if (!movable) return button;

  // ----------------------------------------

  button.ondragstart = event => {
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("application/x-bluemine", String(issue.id));
    button.classList.add("dragging");
  };
  button.ondragend = () => {
    button.classList.remove("dragging");
    document.querySelectorAll(".drop").forEach(el => el.classList.remove("drop"));
  };
  return button;
}

/**
 * board は状態別の列を作り、作成と移動を個別に有効にします。
 *
 * @function board
 * @param {object[]} issues - 表示対象のチケット。
 * @param {object} actions - 詳細表示、作成、移動の関数。作成不可なら add、移動不可なら move が null。
 * @returns {HTMLElement} ボード全体。
 */
function board(issues, actions) {
  const grid = node("div", "board columns is-mobile is-gap-2 is-overflow-x-auto m-0 pb-2");
  for (const [status, name] of Object.entries(statuses)) {
    const items = issues.filter(issue => issue.status === status);
    const count = node("span", "tag is-rounded " + statusColors[status], items.length);
    const header = node("h2", "is-flex is-align-items-center is-gap-1 has-text-weight-semibold", name, count);
    const column = node("section", "column is-flex is-flex-direction-column is-gap-1.5 scheme-ter has-radius-large p-3", header);
    grid.append(column);
    for (const issue of items) column.append(card(issue, actions.open, Boolean(actions.move)));
    if (actions.add) {
      const add = node("button", "button is-small is-ghost ml-auto", icon("plus"));
      add.title = name + "にチケットを追加";
      add.setAttribute("aria-label", add.title);
      add.onclick = () => actions.add(status);
      header.append(add);
      if (!items.length) {
        const empty = node("button", "button is-small is-fullwidth", icon("plus"), node("span", "", "チケットを追加"));
        empty.onclick = add.onclick;
        column.append(empty);
      }
    } else if (!items.length) {
      column.append(node("p", "is-size-7 has-text-centered has-text-text", "チケットなし"));
    }

    // ----------------------------------------

    if (!actions.move) continue;
    column.ondragover = event => {
      if (!event.dataTransfer.types.includes("application/x-bluemine")) return;
      event.preventDefault();
      column.classList.add("drop");
    };
    column.ondragleave = event => {
      if (!column.contains(event.relatedTarget)) column.classList.remove("drop");
    };
    column.ondrop = event => {
      event.preventDefault();
      column.classList.remove("drop");
      const id = Number(event.dataTransfer.getData("application/x-bluemine"));
      const issue = issues.find(item => item.id === id);
      if (issue && issue.status !== status) actions.move(issue, status);
    };
  }
  return grid;
}

// ----------------------------------------

/**
 * table はチケットの一覧、階層と集計に共通する見出しと本体を作ります。
 *
 * @function table
 * @param {string[]} labels - 列の見出し。
 * @returns {HTMLTableElement} 見出し付きの表。
 */
export function table(labels) {
  const el = node("table", "table is-fullwidth is-hoverable");
  const header = el.createTHead().insertRow();
  for (const text of labels) {
    const cell = node("th", "", text);
    cell.scope = "col";
    header.append(cell);
  }
  el.createTBody();
  return el;
}

/**
 * tableRow は伸縮する列を一つ設け、ほかの列は数値やタグの幅を確保します。
 *
 * @function tableRow
 * @param {number} wide - 幅を内容に合わせて伸縮させる列の添字。先頭は 0。
 * @param {...(Node|string)} values - 表示順に並べたセルの内容。
 * @returns {HTMLTableRowElement} 各セルを中央の高さに揃えた行。
 */
export function tableRow(wide, ...values) {
  const row = node("tr", "");
  values.forEach((value, i) => row.append(node("td", i === wide ? "is-vcentered" : "is-vcentered is-narrow", value)));
  return row;
}

/**
 * チケットを一覧表示し、件名から詳細に移動できるようにします。
 *
 * @function list
 * @param {object[]} issues - 表示するチケット。
 * @param {Function} open - 詳細を開く関数。
 * @returns {HTMLElement} 表を含むスクロール領域。
 */
function list(issues, open) {
  const el = table(["番号", "種別", "件名", "状態", "担当者", "優先度", "期日", "作業時間"]);
  for (const issue of issues) {
    const link = node("button", "button is-ghost is-justify-content-flex-start has-text-left px-0 link", issue.title);
    link.onclick = () => open(issue.id);
    const date = node("span", overdue(issue) ? "has-text-danger-on-scheme has-text-weight-semibold" : "", issue.due || "—");
    el.tBodies[0].append(tableRow(2, "#" + issue.id, kindLabel(issue.kind), link, statusLabel(issue.status),
      owner(issue), priorityLabel(issue.priority), date, duration(issue.minutes)));
  }
  return node("div", "table-container", el);
}

/**
 * 絞り込んだチケットの件数と作業時間を状態別に合計します。
 *
 * @function report
 * @param {object[]} issues - 表示するチケット。
 * @returns {HTMLElement} 集計結果。
 */
function report(issues) {
  const el = table(["状態", "チケット数", "割合", "期限超過", "作業時間"]);
  for (const [status, name] of Object.entries({ ...statuses, all: "合計" })) {
    const total = status === "all";
    const group = total ? issues : issues.filter(issue => issue.status === status);
    const percentage = Math.round(group.length / issues.length * 100) + "%";
    const bar = node("progress", "progress is-small mb-0 " + (total ? "is-info" : statusColors[status]), percentage);
    bar.max = issues.length;
    bar.value = group.length;
    bar.setAttribute("aria-label", name + "の割合");
    const ratio = node("div", "is-flex is-align-items-center is-gap-2", bar, percentage);
    const minutes = group.reduce((sum, issue) => sum + issue.minutes, 0);
    const section = total ? el.createTFoot() : el.tBodies[0];
    section.append(tableRow(2, total ? name : statusLabel(status), group.length + "件",
      ratio, group.filter(overdue).length + "件", duration(minutes)));
  }
  return node("div", "table-container report", el);
}

/**
 * render は選択中の表示形式でチケットの表示領域を描き直します。
 *
 * @function render
 * @param {HTMLElement} root - 表示領域。
 * @param {string} view - 表示形式。
 * @param {object[]} issues - 絞り込み後のチケット。
 * @param {object} actions - チケット操作の関数。権限のない作成と移動にはそれぞれ add と move に null を指定します。
 * @returns {void} 返り値はありません。
 */
export function render(root, view, issues, actions) {
  if (view === "calendar") {
    renderCalendar(root, issues, actions.open);
  } else if (view === "board") {
    root.replaceChildren(board(issues, actions));
  } else if (!issues.length) {
    root.replaceChildren(node("p", "notification has-text-centered", "該当するチケットがありません。"));
  } else {
    root.replaceChildren(view === "list" ? list(issues, actions.open) : report(issues));
  }
}
