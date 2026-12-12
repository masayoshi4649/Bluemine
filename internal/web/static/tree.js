import { duration, icon, node, statusLabel, statuses, table, tableRow } from "./views.js";

/**
 * @typedef {object} TreeEntry
 * @property {object} [issue] - チケット。仮の最上位にはありません。
 * @property {number[]} children - 直下の子チケットの番号。入力順を保ちます。
 * @property {number} depth - 階層の深さ。最上位のチケットが 0、仮の最上位が -1 です。
 * @property {number} count - 自身を除く全子孫の件数。
 * @property {number} done - 子孫のうち完了した件数。
 * @property {number} minutes - 自身と全子孫の作業時間の合計分数。
 * @property {string} subStart - 全子孫の開始日と期日のうち最も早い日。日程がなければ空文字列。
 * @property {string} subDue - 全子孫の開始日と期日のうち最も遅い日。日程がなければ空文字列。
 */

/**
 * indexTree は親子の対応を作り、末端から順に作業時間、子孫の進捗と日程を集計します。
 * 日付は YYYY-MM-DD 形式で比較し、開始日か期日だけのチケットはその日を両端とします。
 *
 * @function indexTree
 * @param {object[]} issues - プロジェクト内の全チケット。親のないチケットの parentId は 0 です。
 * @returns {Map<number, TreeEntry>} 番号をキーとする階層情報。番号 0 は仮の最上位です。
 */
export function indexTree(issues) {
  const tree = new Map();
  tree.set(0, { children: [], count: 0, done: 0, minutes: 0, depth: -1, subStart: "", subDue: "" });
  for (const issue of issues) {
    tree.set(issue.id, { issue, children: [], count: 0, done: 0, minutes: issue.minutes, subStart: "", subDue: "" });
  }
  for (const issue of issues) tree.get(issue.parentId).children.push(issue.id);

  // ----------------------------------------

  // 親から深さを決め、その逆順で集計すると、再帰を使わずに全子孫を反映できます。
  const order = [0];
  for (let n = 0; n < order.length; n++) {
    const entry = tree.get(order[n]);
    for (const child of entry.children) {
      tree.get(child).depth = entry.depth + 1;
      order.push(child);
    }
  }
  for (let n = order.length - 1; n > 0; n--) {
    const entry = tree.get(order[n]);
    const parent = tree.get(entry.issue.parentId);
    parent.count += 1 + entry.count;
    parent.done += Number(entry.issue.status === "done") + entry.done;
    parent.minutes += entry.minutes;
    for (const date of [entry.issue.start, entry.issue.due, entry.subStart, entry.subDue]) {
      if (!date) continue;
      if (!parent.subStart || date < parent.subStart) parent.subStart = date;
      if (!parent.subDue || date > parent.subDue) parent.subDue = date;
    }
  }
  return tree;
}

// ----------------------------------------

/**
 * treeRows は絞り込みに一致したチケットとその上位だけを残し、開いた枝を親子順に並べます。
 * matched は検索一致、expandable は絞り込み後も直下に表示対象の子があることを示します。
 *
 * @function treeRows
 * @param {Map<number, TreeEntry>} tree - プロジェクト全体の階層情報。
 * @param {object[]} found - 絞り込みに一致したチケット。
 * @param {Set<number>} folded - 子孫を折りたたむチケットの番号。
 * @returns {Array<TreeEntry & {matched: boolean, expandable: boolean}>} 全体の集計を保持した表示行。一致がなければ空配列。
 */
export function treeRows(tree, found, folded) {
  if (!found.length) return [];
  const matched = new Set();
  const visible = new Set();
  for (const issue of found) {
    matched.add(issue.id);
    // すでに通った上位の経路を再びたどらず、各チケットを一度だけ追加します。
    let id = issue.id;
    while (id && !visible.has(id)) {
      visible.add(id);
      id = tree.get(id).issue.parentId;
    }
  }

  // ----------------------------------------

  const rows = [];
  const stack = tree.get(0).children.slice().reverse();
  while (stack.length) {
    const id = stack.pop();
    if (!visible.has(id)) continue;
    const entry = tree.get(id);
    let expandable = false;
    for (let n = entry.children.length - 1; n >= 0; n--) {
      const child = entry.children[n];
      if (!visible.has(child)) continue;
      expandable = true;
      if (!folded.has(id)) stack.push(child);
    }
    rows.push({ ...entry, matched: matched.has(id), expandable });
  }
  return rows;
}

// ----------------------------------------

/**
 * renderTree は検索で一致したチケットまでの経路を残し、開いた枝だけを画面に並べます。
 *
 * @function renderTree
 * @param {HTMLElement} root - 一覧の表示領域。
 * @param {Map<number, TreeEntry>} tree - プロジェクト全体の階層情報。
 * @param {object[]} found - 絞り込みに一致したチケット。
 * @param {Function} open - 詳細を開く関数。
 * @param {Function|null} child - 指定した親の下で起票する関数。作成不可の場合は null。
 * @returns {void} 返り値はありません。
 */
export function renderTree(root, tree, found, open, child) {
  if (!found.length) {
    root.replaceChildren(node("p", "notification has-text-centered", "該当するチケットがありません。"));
    return;
  }
  const folded = new Set();
  const expand = node("button", "button", "すべて展開");
  const collapse = node("button", "button", "すべて折りたたむ");
  const toolbar = node("div", "buttons are-small has-addons mb-3", expand, collapse);
  const labels = ["チケット", "状態", "子孫の完了数", "合計時間"];
  if (child) labels.push("子を追加");
  const grid = table(labels);
  const rows = grid.tBodies[0];
  const hint = node("p", "help", "時間は自身と子孫の合計です。絞り込み中も上位のチケットと全体の集計を表示します。");
  root.replaceChildren(toolbar, node("div", "table-container mb-3", grid), hint);

  // ----------------------------------------

  /**
   * paint は折りたたみ位置を反映し、親から子の順に各行を構築します。引数はありません。
   *
   * @function paint
   * @returns {void} 返り値はありません。
   */
  function paint() {
    const fragment = document.createDocumentFragment();
    for (const entry of treeRows(tree, found, folded)) {
      const { issue, depth, count, done, minutes, matched, expandable } = entry;
      const id = issue.id;
      const subject = node("div", "is-flex is-align-items-center is-gap-0.5");
      subject.style.paddingInlineStart = Math.min(depth, 6) * 1.5 + "rem";
      if (expandable) {
        const toggle = node("button", "button is-small is-ghost is-flex-shrink-0 fold", icon("chevron"));
        toggle.setAttribute("aria-expanded", String(!folded.has(id)));
        toggle.setAttribute("aria-label", "#" + id + (folded.has(id) ? " を展開" : " を折りたたむ"));
        toggle.onclick = () => {
          if (folded.has(id)) folded.delete(id);
          else folded.add(id);
          paint();
          rows.querySelector('[data-issue="' + id + '"] .fold').focus({ preventScroll: true });
        };
        subject.append(toggle);
      } else {
        subject.append(node("span", "tree-leaf has-text-text has-text-centered is-flex-shrink-0", depth ? "└" : ""));
      }
      const title = node("button", "button is-ghost is-justify-content-flex-start has-text-left px-0 link", "#" + id + " " + issue.title);
      title.onclick = () => open(id);
      if (depth > 6) subject.append(node("span", "tag", (depth + 1) + "層"));
      subject.append(title);
      const cells = [subject, statusLabel(issue.status), count ? done + " / " + count : "—", duration(minutes)];
      if (child) {
        const add = node("button", "button is-small is-ghost", icon("plus"));
        add.title = "#" + id + " に子チケットを追加";
        add.setAttribute("aria-label", add.title);
        add.onclick = () => child(id);
        cells.push(add);
      }
      const row = tableRow(0, ...cells);
      row.className = matched ? "branch" : "branch scheme-ter";
      row.dataset.issue = id;
      fragment.append(row);
    }
    rows.replaceChildren(fragment);
  }
  collapse.onclick = () => {
    for (const [id, entry] of tree) {
      if (id && entry.children.length) folded.add(id);
    }
    paint();
  };
  expand.onclick = () => {
    folded.clear();
    paint();
  };
  paint();
}

// ----------------------------------------

/**
 * relatives は親の候補から自身と子孫を除外し、現在の上位階層と直接の子へのリンクを作ります。
 *
 * @function relatives
 * @param {Map<number, TreeEntry>} tree - プロジェクトの階層情報。
 * @param {number} id - 編集対象の番号。作成時は 0。
 * @param {number} parentId - 初期選択する親番号。親がなければ 0。
 * @param {Function} jump - 別のチケットを開く関数。
 * @param {boolean} [canCreate] - 子チケットを追加できる場合は真。省略時は真。
 * @returns {void} 返り値はありません。
 */
export function relatives(tree, id, parentId, jump, canCreate = true) {
  const select = document.querySelector("#parent");
  const blocked = new Set(id ? [id] : []);
  for (const key of blocked) {
    for (const descendant of tree.get(key).children) blocked.add(descendant);
  }
  select.replaceChildren(new Option("親なし", "0"));
  for (const [key, item] of tree) {
    if (!key || blocked.has(key)) continue;
    select.add(new Option("#" + key + " " + item.issue.title, key));
  }
  select.value = String(parentId);

  // ----------------------------------------

  const family = document.querySelector("#family");
  family.replaceChildren();
  family.hidden = !id;
  if (!id) return;
  const { count, done, children, minutes } = tree.get(id);
  family.hidden = !canCreate && !count && !parentId;
  const heading = node("div", "is-flex is-align-items-center is-flex-wrap-wrap is-justify-content-space-between is-gap-1");
  if (canCreate) {
    const add = node("button", "button is-link is-soft is-small plain", icon("plus"), node("span", "", "子チケットを追加"));
    add.type = "button";
    add.onclick = () => jump(0, id);
    heading.append(add);
  }
  if (count) heading.append(node("span", "tag", "子孫 " + done + "/" + count + " 完了　合計 " + duration(minutes)));
  if (canCreate || count) family.append(heading);
  const ancestors = [];
  for (let key = parentId; key; key = tree.get(key).issue.parentId) ancestors.push(key);
  for (const [label, keys] of [["上位", ancestors.reverse()], ["直下", children]]) {
    if (!keys.length) continue;
    const line = node("div", "relations is-flex is-align-items-center is-gap-1 is-overflow-x-auto py-1",
      node("strong", "is-size-7 is-flex-shrink-0", label));
    for (const key of keys) {
      const issue = tree.get(key).issue;
      const link = node("button", "button is-small is-flex-shrink-0 link", node("span", "clip", "#" + key + " " + issue.title));
      link.type = "button";
      link.title = statuses[issue.status] + "　" + issue.title;
      link.onclick = () => jump(key, 0);
      line.append(link);
    }
    family.append(line);
  }
}
