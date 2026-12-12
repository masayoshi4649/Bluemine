import { icon, kindLabel, kinds, node, statuses } from "./views.js";
import { treeRows } from "./tree.js";
import { monthNavigation, planDays } from "./schedule.js";
import { dayNumber, dayKey, editDates } from "./timeline.js";

const barColors = { todo: "has-background-grey-light", doing: "is-link", review: "is-warning", done: "is-success" };
const iconButton = "button is-ghost is-small p-0 gantt-icon";
let months = 1;

// ----------------------------------------

/**
 * dateText は開始日と期日を、片側だけ指定した場合も区別できる表記にします。
 *
 * @function dateText
 * @param {{start: string, due: string}} dates - 対象の日程。
 * @returns {string} チケットの期間、または指定されている日付とその種類。
 */
function dateText({ start, due }) {
  if (!start && !due) return "日程未設定";
  if (!start || !due) return start ? "開始 " + start : "期日 " + due;
  return start + " 〜 " + due + "（" + (dayNumber(due) - dayNumber(start) + 1) + "日間）";
}

/**
 * position は表示期間内の部分だけを描画し、画面外に続く端のつまみを隠します。
 *
 * @function position
 * @param {HTMLElement} bar - 工程バーまたは集計線。
 * @param {{start: string, due: string}} dates - 開始日と期日。
 * @param {{first: number, size: number}} scale - 先頭の日と表示日数。
 * @returns {boolean} 表示中の期間に日程が含まれる場合は真。
 */
function position(bar, { start, due }, { first, size }) {
  const left = dayNumber(start || due) - first;
  const right = dayNumber(due || start) - first + 1;
  bar.hidden = right <= 0 || left >= size;
  if (bar.hidden) return false;
  bar.style.left = Math.max(0, left) * 100 / size + "%";
  bar.style.width = (Math.min(size, right) - Math.max(0, left)) * 100 / size + "%";
  bar.classList.toggle("short", Math.min(size, right) - Math.max(0, left) < 4);
  bar.classList.toggle("before", left < 0);
  bar.classList.toggle("after", right > size);
  bar.classList.toggle("label-left", right > size * 0.86 && left > size * 0.14);
  bar.classList.toggle("label-inside", right > size * 0.86 && left <= size * 0.14);
  return true;
}

/**
 * summary は子孫すべてを含む期間を読み取り専用の線で示します。
 *
 * @function summary
 * @param {object} entry - 子孫の日程を集計済みの行。
 * @param {object} scale - 日付の表示範囲。
 * @returns {HTMLElement} 期間を表す線。日程がなければ非表示です。
 */
function summary(entry, scale) {
  const dates = { start: entry.subStart, due: entry.subDue };
  const line = node("span", "gantt-summary");
  line.title = (entry.issue ? "子孫全体　" : "プロジェクト全体　") + dateText(dates);
  line.hidden = !dates.start || !position(line, dates, scale);
  return line;
}

// ----------------------------------------

/**
 * enableDrag はバーの移動と伸縮、空き行での範囲指定を日単位に変換します。
 * 指を離すまでチケットは書き換えず、取り消し時や保存失敗時は表示を元に戻します。
 *
 * @function enableDrag
 * @param {HTMLElement} track - チケット 1 件の日付領域。
 * @param {HTMLButtonElement} bar - 日程を表示する工程バー。
 * @param {object} issue - 保存前のチケット。
 * @param {object} scale - 表示開始日と日数。
 * @param {object} actions - 詳細表示と保存の処理。
 * @returns {void} 返り値はありません。
 */
function enableDrag(track, bar, issue, scale, actions) {
  const blank = !issue.start && !issue.due;
  const target = blank ? track : bar;
  let dragged = false;
  bar.onclick = event => {
    if (!dragged || event.detail === 0) actions.open(issue.id);
  };
  target.onpointerdown = event => {
    if (!event.isPrimary || event.button !== 0 || track.inert || event.target.closest(".gantt-summary")) return;
    const { pointerId, clientX } = event;
    const mode = event.target.dataset.handle || "move";
    const bounds = track.getBoundingClientRect();
    const origin = (clientX - bounds.left) * scale.size / bounds.width;
    const anchor = Math.max(0, Math.min(scale.size - 1, Math.floor(origin)));
    const tip = node("output", "tag is-dark is-position-fixed gantt-tip");
    const controller = new AbortController();
    const options = { signal: controller.signal };
    let dates = issue;
    let lastPointer = event;
    dragged = false;
    target.setPointerCapture(pointerId);

    // ----------------------------------------

    /**
     * preview は横方向の移動量を表示位置から求め、ドラッグ中の日程を表示します。
     *
     * @function preview
     * @param {PointerEvent} pointer - ドラッグ中のポインター。
     * @returns {void} 返り値はありません。
     */
    function preview(pointer) {
      if (pointer.pointerId !== pointerId) return;
      lastPointer = pointer;
      const current = track.getBoundingClientRect();
      if (!current.width) return;
      const step = current.width / scale.size;
      const at = (pointer.clientX - current.left) / step;
      const delta = at - origin;
      if (!dragged && Math.abs(delta) < Math.min(4 / step, 0.75)) return;
      if (!dragged) {
        dragged = true;
        track.classList.add("dragging");
        track.append(tip);
      }
      if (blank) {
        const end = Math.max(0, Math.min(scale.size - 1, Math.floor(at)));
        dates = {
          start: dayKey(scale.first + Math.min(anchor, end)),
          due: dayKey(scale.first + Math.max(anchor, end)),
        };
      } else {
        dates = editDates(issue, mode, Math.round(delta));
      }
      position(bar, dates, scale);
      tip.textContent = dateText(dates);
      tip.style.left = Math.max(6, Math.min(innerWidth - tip.offsetWidth - 6, pointer.clientX - tip.offsetWidth / 2)) + "px";
      tip.style.top = Math.max(4, pointer.clientY - 52) + "px";
    }

    /**
     * finish は操作終了時に一時表示とイベントを解除し、確定した日付の差分があれば保存します。
     *
     * @function finish
     * @param {boolean} commit - 日程を確定するときは真。取り消し時は偽。
     * @returns {Promise<void>} 更新処理と一時表示の解除の完了。
     */
    async function finish(commit) {
      controller.abort();
      if (target.hasPointerCapture(pointerId)) target.releasePointerCapture(pointerId);
      tip.remove();
      track.classList.remove("dragging");
      if (!commit) dragged = true;
      if (commit && track.isConnected && (dates.start !== issue.start || dates.due !== issue.due)) {
        track.inert = true;
        await actions.save(issue, dates);
        track.inert = false;
      }
      if (blank) bar.hidden = true;
      else position(bar, issue, scale);
    }

    // ----------------------------------------

    actions.scroll.addEventListener("scroll", () => {
      if (dragged) preview(lastPointer);
    }, options);
    target.addEventListener("pointermove", preview, options);
    target.addEventListener("pointerup", pointer => {
      if (pointer.pointerId !== pointerId) return;
      preview(pointer);
      finish(true);
    }, options);
    for (const name of ["pointercancel", "lostpointercapture"]) {
      target.addEventListener(name, pointer => {
        if (pointer.pointerId === pointerId) finish(false);
      }, options);
    }
    window.addEventListener("keydown", key => {
      if (key.key === "Escape") finish(false);
    }, options);
    window.addEventListener("blur", () => finish(false), options);
  };
}

/**
 * timeline は各チケットの予定、未設定時の入力領域、表示範囲外への移動ボタンを作ります。
 *
 * @function timeline
 * @param {object} entry - チケットの階層情報。
 * @param {object} scale - 表示開始日と日数。
 * @param {object} actions - 詳細表示、保存、表示月変更の処理。日程変更不可なら save が null。
 * @returns {HTMLElement} 日程部分の 1 行。
 */
function timeline(entry, scale, actions) {
  const { issue } = entry;
  const track = node("div", "gantt-track");
  if (entry.subStart) track.append(summary(entry, scale));
  const label = node("span", "gantt-status", statuses[issue.status]);
  const bar = node("button", "button is-small p-0 gantt-bar " + barColors[issue.status], label);
  if (actions.save) {
    const left = node("span", "grip");
    const right = node("span", "grip");
    left.dataset.handle = "start";
    right.dataset.handle = "due";
    left.title = "開始日を変更";
    right.title = "期日を変更";
    bar.prepend(left);
    bar.append(right);
    bar.classList.add("editable");
  } else {
    bar.onclick = () => actions.open(issue.id);
  }
  bar.title = "#" + issue.id + " " + issue.title + "　" + dateText(issue);
  bar.setAttribute("aria-label", bar.title + "　" + statuses[issue.status]);
  track.append(bar);
  if (!issue.start && !issue.due) {
    bar.hidden = true;
    track.append(node("span", "gantt-blank is-size-7 has-text-text", "日程未設定"));
    if (actions.save) {
      track.classList.add("unscheduled");
      track.title = "左右にドラッグして期間を設定";
    }
  } else if (!position(bar, issue, scale)) {
    const earlier = dayNumber(issue.due || issue.start) < scale.first;
    const date = earlier ? issue.due || issue.start : issue.start || issue.due;
    const jump = node("button", "button is-small is-ghost jump" + (earlier ? "" : " next"), earlier ? "← " + date : date + " →");
    jump.title = date + " の月を表示";
    jump.onclick = () => actions.show(date.slice(0, 7));
    track.append(jump);
    return track;
  } else if (!issue.start || !issue.due) {
    bar.classList.add("single");
    label.textContent = (issue.start ? "開始" : "期日") + "・" + statuses[issue.status];
  }
  if (actions.save) enableDrag(track, bar, issue, scale, actions);
  return track;
}

// ----------------------------------------

/**
 * subject は親子の深さ、折りたたみ、子の追加と詳細表示を固定列にまとめます。
 *
 * @function subject
 * @param {object} entry - 絞り込み済みのチケット行。
 * @param {Set<number>} folded - 折りたたんだ親の番号。
 * @param {object} actions - 子の追加、詳細表示、再描画の処理。作成不可なら child が null。
 * @returns {HTMLElement} 左側の固定列。
 */
function subject(entry, folded, actions) {
  const { issue, depth, count, done, expandable } = entry;
  const { id } = issue;
  const cell = node("div", "gantt-subject");
  // 同じ親の次の子があるときだけ、その階層の縦線を下へつなぎます。
  for (let level = Math.max(1, depth - 4); level <= depth; level++) {
    const branch = node("span", "gantt-indent");
    if (actions.continues[level]) branch.classList.add("through");
    if (level === depth) branch.classList.add("elbow");
    cell.append(branch);
  }
  if (expandable) {
    const button = node("button", iconButton + " fold", icon("chevron"));
    button.setAttribute("aria-expanded", String(!folded.has(id)));
    button.setAttribute("aria-label", "#" + id + (folded.has(id) ? " を展開" : " を折りたたむ"));
    button.onclick = () => {
      if (folded.has(id)) folded.delete(id);
      else folded.add(id);
      actions.show();
      actions.scroll.querySelector('[data-issue="' + id + '"] .fold').focus({ preventScroll: true });
    };
    cell.append(button);
  } else {
    cell.append(node("span", "gantt-icon"));
  }
  const type = kindLabel(issue.kind, true);
  type.classList.add("is-hidden-mobile");
  type.title = kinds[issue.kind];
  const title = node("button", "button is-ghost is-small p-0 gantt-title", type, node("span", "has-text-text", "#" + id),
    node("span", "clip", issue.title));
  title.title = kinds[issue.kind] + " #" + id + " " + issue.title + "　" + dateText(issue);
  title.onclick = () => actions.open(id);
  if (depth > 5) cell.append(node("span", "has-text-text is-size-7 is-flex-shrink-0 mr-1", (depth + 1) + "層"));
  cell.append(title);
  if (count) {
    const progress = node("span", "tag is-link is-soft px-1 ml-1", done + "/" + count);
    progress.title = "子孫 " + count + " 件中 " + done + " 件完了";
    cell.append(progress);
  }
  if (actions.child) {
    const add = node("button", iconButton + " add-child", icon("plus"));
    add.title = "#" + id + " に子チケットを追加";
    add.setAttribute("aria-label", add.title);
    add.onclick = () => {
      folded.delete(id);
      actions.child(id);
    };
    cell.append(add);
  }
  return cell;
}

/**
 * axis は日単位または週単位の目盛りと、全行に共通の縦罫線を構成します。
 *
 * @function axis
 * @param {object[]} days - 表示対象の日付。
 * @param {HTMLElement} grid - 全行を格納する領域。
 * @returns {HTMLElement} 月と日付の見出し。
 */
function axis(days, grid) {
  const labels = node("div", "gantt-months");
  const ticks = node("div", "gantt-ticks");
  const guides = node("div", "gantt-guides");
  guides.setAttribute("aria-hidden", "true");
  let month;
  for (const day of days) {
    if (day.day === 1) {
      month = node("span", "", day.key.slice(0, 4) + "年" + Number(day.key.slice(5, 7)) + "月");
      labels.append(month);
    }
    month.style.flexGrow = day.day;
    const tick = node("span", day.className);
    if (months === 1) tick.append(day.day, node("small", "", day.label));
    else if (day.weekday === 1) tick.append(node("span", "week", day.day));
    tick.title = day.key + " " + day.label + "曜日";
    ticks.append(tick);
    const guide = node("span", day.className);
    if (day.day === 1) guide.classList.add("first-day");
    else if (day.weekday === 1) guide.classList.add("monday");
    guides.append(guide);
  }
  grid.append(guides);
  return node("div", "gantt-axis is-size-7 has-text-weight-semibold", labels, ticks);
}

// ----------------------------------------

/**
 * renderGantt は親子を同じ時間軸に並べ、月移動と折りたたみを反映します。
 * 日程の保存時は、表示していたプロジェクトの展開状態とスクロール位置を維持します。
 *
 * @function renderGantt
 * @param {HTMLElement} root - ガントチャートの表示先。
 * @param {Map<number, object>} tree - 集計済みの階層情報。
 * @param {object[]} found - 検索に一致したチケット。
 * @param {object} project - 現在表示しているプロジェクト。
 * @param {object} actions - 絞り込み条件の識別子と、詳細表示、子の追加、日程保存の処理。作成不可なら child、日程変更不可なら save が null。
 * @returns {void} 返り値はありません。
 */
export function renderGantt(root, tree, found, project, actions) {
  const previous = root.querySelector(".gantt");
  const same = previous?.dataset.project === String(project.id);
  const oldScroll = same ? previous.querySelector(".gantt-scroll") : null;
  const folded = same && previous.dataset.filter === actions.filter ? previous.folded : new Set();
  const panel = node("section", "box p-0 plan-panel gantt");
  panel.dataset.project = project.id;
  panel.dataset.filter = actions.filter;
  panel.folded = folded;
  const scroll = node("div", "gantt-scroll");
  scroll.setAttribute("role", "region");
  scroll.tabIndex = 0;
  const heading = node("input", "input is-small has-text-weight-semibold gantt-picker");
  heading.type = "month";
  heading.min = "0001-01";
  heading.max = "9999-12";
  heading.setAttribute("aria-label", "表示開始月");
  const zoom = node("div", "buttons has-addons are-small mb-0 zoom");
  zoom.setAttribute("role", "group");
  zoom.setAttribute("aria-label", "表示期間");
  const expand = node("button", "button is-ghost px-1", "すべて展開");
  const collapse = node("button", "button is-ghost px-1", "すべて折りたたむ");
  const folds = node("div", "buttons are-small is-gap-0.5 mb-0 ml-auto", expand, collapse);
  const toolbar = node("div", "is-flex is-flex-wrap-wrap is-align-items-center is-gap-1.5 p-3",
    heading, monthNavigation(show), zoom, folds);
  const hint = node("div", "is-flex is-flex-wrap-wrap is-gap-1.5 is-size-7 has-text-text px-4 py-2",
    node("span", "is-flex is-align-items-center is-gap-1 legend-range", "子孫の期間"));
  if (actions.save) {
    hint.append(node("span", "", "バーを移動・両端で期間を調整"), node("span", "", "空欄をドラッグして日程を設定"),
      node("span", "", "Esc で取消"));
  }
  const initialLeft = oldScroll?.scrollLeft;
  const initialTop = oldScroll && previous.dataset.filter === actions.filter ? oldScroll.scrollTop : 0;

  // ----------------------------------------

  /**
   * show は表示範囲を更新し、折りたたみ中の子孫を除いた行を構築します。
   *
   * @function show
   * @param {number|string} [step] - 月の移動量または移動先の年月。0 は今月、省略時は現状維持。
   * @returns {void} 返り値はありません。
   */
  function show(step) {
    const days = planDays(step, months);
    const scale = { first: dayNumber(days[0].key), size: days.length };
    const grid = node("div", "gantt-grid" + (months > 1 ? " compact" : ""));
    grid.style.setProperty("--timeline", days.length * ({ 1: 22, 3: 7, 6: 4 })[months] + "px");
    heading.value = days[0].key.slice(0, 7);
    scroll.setAttribute("aria-label", days[0].key + " から " + days.at(-1).key + " のガントチャート");
    for (const button of zoom.children) {
      const selected = Number(button.value) === months;
      button.classList.toggle("is-link", selected);
      button.classList.toggle("is-selected", selected);
      button.setAttribute("aria-pressed", String(selected));
    }
    const header = node("div", "gantt-row gantt-header",
      node("div", "gantt-subject is-justify-content-space-between is-size-7 has-text-weight-semibold px-3",
        "チケット", node("span", "is-hidden-mobile has-text-weight-normal", "子孫の完了数")), axis(days, grid));
    grid.append(header);
    const total = tree.get(0);
    const title = node("div", "gantt-subject is-gap-1 has-text-link-bold has-text-weight-semibold px-3",
      icon("folder"), node("span", "clip", project.name), node("span", "tag is-link ml-auto px-1", total.done + "/" + total.count));
    grid.append(node("div", "gantt-row gantt-project", title, node("div", "gantt-track", summary(total, scale))));

    // ----------------------------------------

    const rows = treeRows(tree, found, folded);
    const lastChild = new Map();
    for (const { issue } of rows) lastChild.set(issue.parentId, issue.id);
    const controls = { ...actions, show, scroll, continues: [] };
    for (const entry of rows) {
      const { issue, depth } = entry;
      controls.continues[depth] = issue.id !== lastChild.get(issue.parentId);
      const row = node("div", "gantt-row", subject(entry, folded, controls), timeline(entry, scale, controls));
      row.dataset.issue = entry.issue.id;
      row.dataset.depth = entry.depth;
      if (entry.count) row.classList.add("parent");
      if (!entry.matched) row.classList.add("context");
      grid.append(row);
    }
    if (!found.length) grid.append(node("p", "has-text-centered has-text-text is-size-7 p-4", "該当するチケットがありません。"));
    const firstDraw = !scroll.childElementCount;
    const left = firstDraw ? initialLeft : scroll.scrollLeft;
    const top = firstDraw ? initialTop : scroll.scrollTop;
    scroll.replaceChildren(grid);
    scroll.scrollTop = top;
    scroll.scrollLeft = step === undefined ? left || 0 : 0;
    if (step === 0 || left === undefined) {
      const today = grid.querySelector(".gantt-ticks .plan-today");
      const width = scroll.clientWidth - header.firstChild.offsetWidth;
      if (today) scroll.scrollLeft = today.offsetLeft - (width - today.offsetWidth) / 2;
    }
  }

  // ----------------------------------------

  heading.onchange = () => {
    if (heading.validity.valid && /^\d{4}-(0[1-9]|1[0-2])$/.test(heading.value)) show(heading.value);
    else show();
  };
  for (const count of [1, 3, 6]) {
    const button = node("button", "button plan-switch", count + "か月");
    button.value = count;
    button.onclick = () => {
      months = count;
      show(heading.value);
    };
    zoom.append(button);
  }
  collapse.onclick = () => {
    for (const [id, entry] of tree) if (id && entry.children.length) folded.add(id);
    show();
  };
  expand.onclick = () => {
    folded.clear();
    show();
  };
  panel.append(toolbar, scroll, hint);
  root.replaceChildren(panel);
  show();
}
