import { avatar, duration, icon, kinds, node, overdue, priorities, render, statuses, views } from "./views.js";
import { indexTree, relatives, renderTree } from "./tree.js";
import { openAdmin } from "./admin.js";
import { renderGantt } from "./gantt.js";

const entry = document.querySelector("#entry");
const login = document.querySelector("#login");
const personal = document.querySelector("#personal-dialog");
const first = document.querySelector("#first");
const workspace = document.querySelector("#workspace");
const projectDialog = document.querySelector("#project-dialog");
const issueDialog = document.querySelector("#issue-dialog");
const filters = document.querySelector("#filters");
const editor = document.querySelector("#issue-form");
const comment = document.querySelector("#comment");
const checks = document.querySelector("#checks");
const file = document.querySelector("#file");
const preview = document.querySelector("#preview");
const viewer = document.querySelector("#viewer");
const notice = document.querySelector("#notice");
const mobile = matchMedia("(max-width: 768px)");
let info, project, editing, projectDraft, timer;
let issues = [];
let attachment;
let tree, dirty = false;
let view = "board";
let generation = 0;

// ----------------------------------------

/**
 * 同じサーバーの API とチケット情報や画像をやり取りします。
 *
 * @function api
 * @param {string} path - API 内の経路。
 * @param {string} [method] - HTTP メソッド。
 * @param {object|FormData} [body] - 送信内容。
 * @returns {Promise<any>} 読み込んだ結果。
 * @throws {Error} 通信や保存に失敗した場合に表示用の例外を返します。
 */
async function api(path, method = "GET", body) {
  let response;
  const headers = { "X-Bluemine": "1" };
  if (body && !(body instanceof FormData)) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(body);
  }
  try {
    response = await fetch("/api/" + path, { method, headers, body });
  } catch {
    throw new Error("サーバーに接続できません。接続を確認してください。");
  }
  if (response.status === 204) return;
  if (response.status === 401 && path !== "login") {
    generation++;
    document.querySelector("#admin-dialog")?.close();
    personal.close();
    viewer.close();
    issueDialog.close();
    projectDialog.close();
    showEntry(true);
    project = null;
    issues = [];
    tree = null;
    document.querySelector("#content").replaceChildren();
    filters.reset();
    throw new Error("ログインしてください。");
  }
  if (response.ok && response.headers.get("Content-Type")?.startsWith("image/")) return response.blob();
  const result = await response.json();
  if (response.status === 409 && method === "PUT" && path.startsWith("issues/")) {
    throw new Error("他の編集が先に保存されました。画面右上の更新ボタンで最新の内容を確認してください。");
  }
  if (!response.ok) throw new Error(result.error || "処理に失敗しました。");
  return result;
}

/**
 * 操作結果を短時間だけ表示します。
 *
 * @function inform
 * @param {string} message - 表示内容。
 * @returns {void} 返り値はありません。
 */
function inform(message) {
  clearTimeout(timer);
  notice.textContent = message;
  notice.hidden = false;
  timer = setTimeout(() => { notice.hidden = true; }, 4000);
}

/**
 * フォームの二重送信を防ぎ、入力内容を維持したままエラーを表示します。
 *
 * @function onSubmit
 * @param {HTMLFormElement} form - 対象のフォーム。
 * @param {Function} save - 入力データと送信ボタンを受け取り保存する関数。
 * @returns {void} 返り値はありません。
 */
function onSubmit(form, save) {
  form.onsubmit = async event => {
    event.preventDefault();
    const panel = form.closest("dialog") || form;
    if (panel.inert) return;
    const values = Object.fromEntries(new FormData(form));
    const error = form.querySelector(".error");
    panel.inert = true;
    error.textContent = "";
    try {
      await save(values, event.submitter);
    } catch (e) {
      error.textContent = e.message;
    } finally {
      panel.inert = false;
    }
  };
}

/**
 * 選択肢を差し替え、有効な選択値は維持します。
 *
 * @function options
 * @param {HTMLSelectElement} select - 選択欄。
 * @param {object} values - 値と表示名の対応。
 * @returns {void} 返り値はありません。
 */
function options(select, values) {
  const value = select.value;
  select.replaceChildren(...Object.entries(values).map(([key, name]) => new Option(name, key)));
  if (Object.hasOwn(values, value)) select.value = value;
}

/**
 * ログイン画面と初回の作成画面を切り替えます。
 *
 * @function showEntry
 * @param {boolean} signIn - ログインを求める場合は真。
 * @returns {void} 返り値はありません。
 */
function showEntry(signIn) {
  workspace.hidden = true;
  entry.hidden = false;
  first.hidden = signIn;
  login.hidden = !signIn;
  if (signIn) {
    document.title = "Bluemine";
    document.querySelectorAll(".app-name").forEach(el => { el.textContent = "Bluemine"; });
    login.elements.login.focus();
  } else {
    first.elements.login.focus();
  }
}

// ----------------------------------------

/**
 * 表示中のプロジェクトとチケットを直接開けるように URL を更新します。
 *
 * @function address
 * @param {number} [issue] - チケット番号。
 * @returns {void} 返り値はありません。
 */
function address(issue) {
  if (!project) return;
  const url = new URL(location.href);
  url.search = new URLSearchParams({ project: project.id, view });
  if (issue) url.searchParams.set("issue", issue);
  history.replaceState(null, "", url);
}

/**
 * 画面サイズに応じたメニューの表示状態を設定します。
 *
 * @function sidebar
 * @param {boolean} open - 表示する場合は真。
 * @returns {void} 返り値はありません。
 */
function sidebar(open) {
  workspace.classList.toggle("expanded", open);
  document.querySelector("#toggle").setAttribute("aria-expanded", String(open));
}

/**
 * 表示形式とプロジェクトを選ぶボタンを作り直します。引数はありません。
 *
 * @function navigation
 * @returns {void} 返り値はありません。
 */
function navigation() {
  const menu = document.querySelector("#views");
  const projects = document.querySelector("#projects");
  menu.replaceChildren();
  projects.replaceChildren();
  for (const [key, label] of Object.entries(views)) {
    const button = node("button", "is-flex is-align-items-center is-gap-3" + (view === key ? " is-active" : ""), icon(key), label);
    if (key === view) button.setAttribute("aria-current", "page");
    button.onclick = () => {
      view = key;
      if (mobile.matches) sidebar(false);
      display();
    };
    menu.append(node("li", "", button));
  }
  for (const p of info.projects) {
    const button = node("button", "is-flex is-align-items-center is-gap-3" + (p.id === project.id ? " is-selected" : ""), icon("folder"), node("span", "clip", p.name));
    if (p.id === project.id) button.setAttribute("aria-current", "true");
    button.title = p.name;
    button.onclick = () => {
      if (mobile.matches) sidebar(false);
      loadProject(p, true).catch(e => inform(e.message));
    };
    projects.append(node("li", "", button));
  }
}

/**
 * 待ち合わせ中に別のプロジェクトが選ばれた場合は古い応答を破棄します。
 *
 * @function loadProject
 * @param {object} selected - 表示するプロジェクト。
 * @param {boolean} reset - 絞り込み条件を初期化するかどうか。
 * @returns {Promise<void>} 表示の完了。
 */
async function loadProject(selected, reset) {
  const request = ++generation;
  const result = await api("projects/" + selected.id + "/issues");
  if (request !== generation) return;
  project = selected;
  issues = result;
  if (reset) filters.reset();
  entry.hidden = true;
  workspace.hidden = false;
  document.querySelector("#empty-project").hidden = true;
  document.querySelector(".canvas").hidden = false;
  document.querySelector("#views").hidden = false;
  document.querySelector("#project-members").hidden = !can("members");
  document.querySelector("#edit-project").hidden = !can("project");
  document.querySelector("#add-issue").hidden = !can("create");
  document.title = project.name + " | " + info.name;
  document.querySelector("#project-name").textContent = project.name;
  document.querySelector("#project-name").title = project.description;
  display();
}

/**
 * ログイン状態、プロジェクト、初期画面をサーバーから復元します。引数はありません。
 *
 * @function start
 * @returns {Promise<void>} 初期化の完了。
 */
async function start() {
  const params = new URLSearchParams(location.search);
  info = await api("workspace");
  info.templates ??= [];
  if (info.setup) {
    showEntry(false);
    return;
  }
  const create = info.user.admin || info.user.canCreate;
  document.querySelectorAll(".app-name").forEach(el => { el.textContent = info.name; });
  document.querySelectorAll(".logout").forEach(el => { el.hidden = false; });
  document.querySelector("#actor").replaceChildren(avatar(info.actor), node("span", "clip", info.actor));
  document.querySelector("#management").hidden = !info.user.admin;
  document.querySelector("#add-project").hidden = !create;
  document.title = info.name;
  if (!info.projects.length) {
    project = null;
    issues = [];
    tree = null;
    entry.hidden = true;
    workspace.hidden = false;
    document.querySelector("#views").hidden = true;
    document.querySelector("#content").replaceChildren();
    document.querySelector("#projects").replaceChildren();
    document.querySelector("#edit-project").hidden = true;
    document.querySelector("#project-members").hidden = true;
    document.querySelector("#project-name").textContent = "プロジェクト";
    document.querySelector("#project-name").title = "";
    document.querySelector(".canvas").hidden = true;
    const empty = document.querySelector("#empty-project");
    empty.hidden = false;
    empty.querySelector(".hint").textContent = create
      ? "プロジェクトを作成し、メンバーとロールを設定しましょう。"
      : "プロジェクトの管理者に参加を依頼してください。参加後は右上の更新ボタンを押してください。";
    document.querySelector("#create-first-project").hidden = !create;
    history.replaceState(null, "", "/");
    return;
  }
  const selected = info.projects.find(p => p.id === Number(params.get("project"))) || info.projects[0];
  view = Object.hasOwn(views, params.get("view")) ? params.get("view") : "board";
  await loadProject(selected, Boolean(project && project.id !== selected.id));
  const id = Number(params.get("issue"));
  if (id && issues.some(i => i.id === id)) openIssue(id);
}

// ----------------------------------------

/**
 * can は表示中のプロジェクトで操作を許可されているか確認します。
 *
 * @function can
 * @param {string} permission - 操作ごとの権限名。
 * @returns {boolean} 操作できるときは真。
 */
function can(permission) {
  return Boolean(project?.permissions.includes(permission));
}

/**
 * assigneeKey は同名の個人とグループを区別し、担当者を選択欄の値に変換します。
 *
 * @function assigneeKey
 * @param {object} issue - 対象のチケット。
 * @returns {string} グループ番号、個人名または未割り当ての識別値。
 */
function assigneeKey(issue) {
  if (issue.assigneeGroupId) return "g:" + issue.assigneeGroupId;
  if (!issue.assignee) return "none";
  return (issue.assigneeUserId ? "@" : "~") + issue.assignee;
}

/**
 * matchesOwner は自分の所属グループも含めて担当条件を判定します。
 *
 * @function matchesOwner
 * @param {object} issue - 対象のチケット。
 * @param {string} filter - 絞り込み欄の値。
 * @returns {boolean} 指定した担当の範囲に含まれるときは真。
 */
function matchesOwner(issue, filter) {
  if (!filter) return true;
  if (filter !== "mine") return assigneeKey(issue) === filter;
  return issue.assigneeUserId === info.user.id || project.myGroupIds?.includes(issue.assigneeGroupId) === true;
}

/**
 * assignOptions は割り当て可能な参加者とグループから選択肢を作ります。
 * 割り当て対象から外れた場合も元の担当を保持できるようにします。
 *
 * @function assignOptions
 * @param {object} issue - 編集対象または新規チケットの既定値。
 * @returns {void} 返り値はありません。
 */
function assignOptions(issue) {
  const select = editor.elements.assignee;
  select.replaceChildren(new Option("未割り当て", "none"));
  const people = node("optgroup", "");
  people.label = "ユーザー";
  for (const name of project.members || []) people.append(new Option(name, "@" + name));
  if (people.children.length) select.append(people);
  const groups = node("optgroup", "");
  groups.label = "グループ";
  for (const group of project.assignableGroups || []) groups.append(new Option("グループ　" + group.name, "g:" + group.id));
  if (groups.children.length) select.append(groups);
  const current = assigneeKey(issue);
  if (![...select.options].some(option => option.value === current)) {
    const name = issue.assigneeGroupId ? "グループ　" + issue.assigneeGroupName : issue.assignee;
    select.add(new Option(name + "（現在の担当を維持）", current));
  }
  select.value = current;
}

// ----------------------------------------

/**
 * フィルターの候補と表示形式を現在のプロジェクトに合わせます。引数はありません。
 *
 * @function display
 * @returns {void} 返り値はありません。
 */
function display() {
  tree = indexTree(issues);
  navigation();
  address();
  document.querySelector("#heading").textContent = views[view];
  const people = { "": "担当者", none: "未割り当て", mine: "自分と所属グループ" };
  for (const name of project.members || []) people["@" + name] = name;
  for (const item of project.assignableGroups || []) people["g:" + item.id] = "グループ　" + item.name;
  for (const issue of issues) {
    if (issue.assigneeGroupId) people[assigneeKey(issue)] = "グループ　" + issue.assigneeGroupName;
    else if (issue.assignee) people[assigneeKey(issue)] = issue.assignee + (issue.assigneeUserId ? "" : "（旧担当名）");
  }
  options(filters.elements.assignee, people);
  draw();
}

/**
 * すべての絞り込み条件を満たすチケットを表示します。引数はありません。
 *
 * @function draw
 * @returns {void} 返り値はありません。
 */
function draw() {
  const conditions = new FormData(filters);
  const { query, assignee, kind, priority, status, late } = Object.fromEntries(conditions);
  const keyword = query.trim().toLowerCase();
  const found = issues.filter(i =>
    (!kind || kind === i.kind) && (!status || status === i.status) && (!priority || priority === i.priority) &&
    (!late || overdue(i)) && matchesOwner(i, assignee) &&
    (!keyword || ("#" + i.id + " " + i.title + " " + i.description).toLowerCase().includes(keyword)));
  document.querySelector("#mine").setAttribute("aria-pressed", String(assignee === "mine"));
  document.querySelector("#mine").classList.toggle("is-soft", assignee !== "mine");
  document.querySelector("#clear-filters").hidden = !(query || assignee || kind || priority || status || late);
  document.querySelector("#count").textContent = found.length + "件";
  const root = document.querySelector("#content");
  const child = can("create") ? id => openIssue(0, "todo", id) : null;
  if (view === "gantt") {
    renderGantt(root, tree, found, project, {
      filter: new URLSearchParams(conditions).toString(),
      open: openIssue, child, save: can("edit") ? reschedule : null,
    });
    return;
  }
  if (view === "tree") {
    renderTree(root, tree, found, openIssue, child);
    return;
  }
  render(root, view, found, {
    add: can("create") ? state => openIssue(0, state) : null, open: openIssue, move: can("edit") ? move : null,
  });
}

/**
 * 登録または更新したチケットを画面に反映します。
 *
 * @function replaceIssue
 * @param {object} saved - サーバーで確定したチケット。
 * @returns {void} 返り値はありません。
 */
function replaceIssue(saved) {
  if (saved.projectId !== project?.id) return;
  const at = issues.findIndex(i => i.id === saved.id);
  if (at === -1) issues.unshift(saved);
  else issues[at] = saved;
  display();
}

/**
 * 日程だけを変更し、編集開始時の版を使って同時更新を検出します。
 *
 * @function reschedule
 * @param {object} issue - ドラッグ前のチケット。
 * @param {{start: string, due: string}} dates - 変更後の開始日と期日。
 * @returns {Promise<void>} 保存と画面への反映、またはエラー表示の完了。
 */
async function reschedule(issue, dates) {
  try {
    const saved = await api("issues/" + issue.id, "PUT", { ...issue, ...dates });
    replaceIssue(saved);
    inform("#" + saved.id + " の日程を更新しました。");
  } catch (e) {
    inform(e.message);
  }
}

/**
 * 移動先の列を新しい状態として保存します。
 *
 * @function move
 * @param {object} issue - 移動前のチケット。
 * @param {string} status - 移動先の状態。
 * @returns {Promise<void>} 保存と表示更新の完了。
 */
async function move(issue, status) {
  try {
    const saved = await api("issues/" + issue.id, "PUT", { ...issue, status });
    replaceIssue(saved);
    inform("#" + saved.id + " を「" + statuses[status] + "」に移動しました。");
  } catch (e) {
    inform(e.message);
  }
}

// ----------------------------------------

/**
 * 新規プロジェクトまたは編集中のプロジェクトを保存します。
 *
 * @function saveProject
 * @param {object} values - プロジェクト名、説明とグループ割り当て設定。
 * @returns {Promise<void>} 保存と画面切り替えの完了。
 */
async function saveProject(values) {
  const original = projectDraft;
  const invite = !original && document.querySelector("#invite-after").checked;
  values.groupAssignment = values.groupAssignment === "" ? null : values.groupAssignment === "true";
  const saved = original
    ? await api("projects/" + original.id, "PUT", { ...values, version: original.version })
    : await api("projects", "POST", values);
  if (original) {
    info.projects = info.projects.map(p => p.id === saved.id ? saved : p);
  } else {
    info.projects.push(saved);
    view = "board";
  }
  projectDialog.close();
  await loadProject(saved, !original);
  if (invite) await manage("members");
}

/**
 * プロジェクトの入力画面を開きます。
 *
 * @function editProject
 * @param {object} [current] - 編集するプロジェクト。省略時は新規作成。
 * @returns {void} 返り値はありません。
 */
function editProject(current) {
  if (mobile.matches) sidebar(false);
  projectDraft = current;
  const form = document.querySelector("#project-form");
  document.querySelector("#project-title").textContent = current ? "プロジェクトを編集" : "プロジェクトを追加";
  form.querySelector(".error").textContent = "";
  form.elements.name.value = current?.name || "";
  form.elements.description.value = current?.description || "";
  form.elements.groupAssignment.options[0].textContent = "既定の設定を使用（" + (info.groupAssignmentDefault ? "オン" : "オフ") + "）";
  form.elements.groupAssignment.value = String(current?.groupAssignment ?? "");
  document.querySelector("#after-create").hidden = Boolean(current);
  document.querySelector("#invite-after").checked = true;
  projectDialog.showModal();
  form.elements.name.focus();
}

// ----------------------------------------

/**
 * 完了状態と項目名を一緒に操作できる確認欄を追加します。
 *
 * @function addCheck
 * @param {object} [item] - 項目名と完了状態。
 * @returns {HTMLInputElement} 項目名の入力欄。
 */
function addCheck(item = {}) {
  const done = node("input", "");
  done.type = "checkbox";
  done.checked = Boolean(item.done);
  done.setAttribute("aria-label", "確認済み");
  const text = node("input", "input is-small");
  text.placeholder = "確認項目";
  text.setAttribute("aria-label", text.placeholder);
  text.value = item.text || "";
  text.required = true;
  text.maxLength = 200;
  const remove = node("button", "delete is-small");
  remove.type = "button";
  remove.setAttribute("aria-label", "項目を削除");
  const row = node("div", "check field is-flex is-align-items-center is-gap-3", done, text, remove);
  remove.onclick = () => {
    dirty = true;
    row.remove();
  };
  checks.append(row);
  return text;
}

/**
 * 既存チケットの編集、または指定した状態での作成を始めます。
 *
 * @function openIssue
 * @param {number} id - チケット番号。新規作成では 0。
 * @param {string} [status] - 新規作成時の状態。
 * @param {number} [parentId] - 新規作成時の親チケット番号。指定しない場合は親なし。
 * @returns {void} 返り値はありません。
 */
function openIssue(id, status = "todo", parentId = 0) {
  if (!id && !can("create")) return;
  dirty = false;
  editing = issues.find(issue => issue.id === id);
  const values = editing || { status, kind: "task", priority: "normal" };
  editor.reset();
  comment.reset();
  attach();
  issueDialog.querySelectorAll(".error").forEach(el => { el.textContent = ""; });
  for (const name of ["title", "kind", "status", "priority", "start", "due", "description"]) {
    editor.elements[name].value = values[name] || "";
  }
  checks.replaceChildren();
  for (const check of values.checks || []) addCheck(check);
  assignOptions(values);
  const writable = can(editing ? "edit" : "create");
  for (const field of editor.elements) {
    if (field.classList.contains("dismiss")) continue;
    field.disabled = !writable;
    if (field.tagName === "BUTTON") field.hidden = !writable;
  }
  comment.hidden = !can("comment") && !can("attach") && !can("time");
  comment.elements.body.hidden = !can("comment");
  comment.elements.minutes.closest("label").hidden = !can("time");
  document.querySelector("#attachment").hidden = !can("attach");
  relatives(tree, id, editing?.parentId ?? parentId, jump, can("create"));
  document.querySelector("#issue-heading").textContent = id ? "チケット #" + id : parentId ? "子チケットを作成" : "チケットを作成";
  document.querySelector("#save-issue").textContent = id ? "変更を保存" : "作成";
  document.querySelector("#template-label").hidden = Boolean(editing) || !info.templates.length;
  editor.elements.template.replaceChildren(new Option("選択してください", ""),
    ...info.templates.map((t, index) => new Option(t.name, index)));
  document.querySelector("#activity").hidden = !editing;
  address(id);
  if (editing) loadEvents(editing);
  if (!issueDialog.open) issueDialog.showModal();
  if (writable) editor.elements.title.focus();
  else issueDialog.querySelector(".dismiss").focus();
  issueDialog.querySelector(".modal-card-body").scrollTop = 0;
}

/**
 * 未送信の内容を確認してから親子間を移動します。
 *
 * @function jump
 * @param {number} id - 開く番号。0 なら新規作成。
 * @param {number} parentId - 新規作成時の親番号。
 * @returns {void} 返り値はありません。
 */
function jump(id, parentId) {
  if ((dirty || attachment || comment.elements.body.value || comment.elements.minutes.value) &&
      !confirm("未保存の入力を破棄して移動しますか？")) return;
  openIssue(id, "todo", parentId);
}

/**
 * 保存済みの履歴を取得し、別のチケットに切り替わっていなければ表示します。
 *
 * @function loadEvents
 * @param {object} issue - 閲覧中のチケット。
 * @returns {Promise<void>} 履歴の表示完了。
 */
async function loadEvents(issue) {
  const events = document.querySelector("#events");
  const total = document.querySelector("#total-time");
  events.textContent = "読み込み中…";
  total.textContent = "";
  try {
    const rows = await api("issues/" + issue.id + "/events");
    if (editing !== issue) return;
    events.replaceChildren();
    issue.minutes = rows.reduce((sum, row) => sum + row.minutes, 0);
    total.textContent = "合計 " + duration(issue.minutes);
    for (const row of rows) {
      const time = new Date(row.createdAt).toLocaleString("ja-JP", { dateStyle: "short", timeStyle: "short" });
      const header = node("div", "is-flex is-align-items-center is-flex-wrap-wrap is-gap-3",
        node("strong", "", row.actor), node("time", "has-text-text is-size-7", time));
      if (row.minutes) header.append(node("span", "tag is-info is-soft", duration(row.minutes)));
      const item = node("li", "media is-block", header);
      if (row.body) item.append(node("p", "mt-2", row.body));
      if (row.imageType) {
        const show = node("button", "button is-small is-link is-soft mt-2", icon("attachment"), node("span", "", "添付画像を表示"));
        show.onclick = () => showImage(row, show);
        item.append(show);
      }
      events.append(item);
    }
  } catch (e) {
    if (editing === issue) events.textContent = e.message;
  }
}

// ----------------------------------------

/**
 * 画像を選択または貼り付けた段階で種類と大きさを確認し、送信前のプレビューを更新します。
 *
 * @function attach
 * @param {File} [image] - 送信する画像。省略時は選択を解除。
 * @returns {void} 返り値はありません。
 */
function attach(image) {
  file.value = "";
  const error = comment.querySelector(".error");
  error.textContent = "";
  if (image && (!["image/png", "image/jpeg"].includes(image.type) || image.size > 4 * 1024 * 1024)) {
    error.textContent = "4 MiB 以下の PNG または JPEG を指定してください。";
    image = undefined;
  }
  if (attachment) URL.revokeObjectURL(preview.src);
  attachment = image;
  if (image) preview.src = URL.createObjectURL(image);
  else preview.removeAttribute("src");
  preview.hidden = !image;
  document.querySelector("#remove-image").hidden = !image;
  document.querySelector("#limit").hidden = Boolean(image);
}

/**
 * 明示的に選んだ記録の画像を読み込み、閉じたら一時 URL を解放します。
 *
 * @function showImage
 * @param {object} row - 対象の作業記録。
 * @param {HTMLButtonElement} button - 表示を要求したボタン。
 * @returns {Promise<void>} 画像の読み込みと表示の完了。
 */
async function showImage(row, button) {
  button.disabled = true;
  try {
    const blob = await api("issues/" + row.issueId + "/images/" + row.id);
    if (!button.isConnected || !issueDialog.open || viewer.open) return;
    const image = viewer.querySelector("img");
    image.src = URL.createObjectURL(blob);
    viewer.onclose = () => {
      URL.revokeObjectURL(image.src);
      image.removeAttribute("src");
    };
    viewer.showModal();
  } catch (e) {
    comment.querySelector(".error").textContent = e.message;
  } finally {
    button.disabled = false;
  }
}

document.querySelector("#remove-image").onclick = () => attach();
file.onchange = () => attach(file.files[0]);
comment.onpaste = event => {
  if (!can("attach")) return;
  const image = event.clipboardData.files[0];
  if (!image) return;
  event.preventDefault();
  attach(image);
};

// ----------------------------------------

onSubmit(login, async values => {
  await api("login", "POST", values);
  login.reset();
  await start();
});
for (const button of document.querySelectorAll(".logout")) {
  button.onclick = async () => {
    try {
      await api("logout", "POST");
      location.replace("/");
    } catch (e) { inform(e.message); }
  };
}

onSubmit(first, async ({ login, name, password, confirm }) => {
  if (password !== confirm) throw new Error("確認用パスワードが一致しません。");
  await api("setup", "POST", { login, name, password });
  first.reset();
  await start();
});

// ----------------------------------------

/**
 * manage はシステム全体または特定のプロジェクトの管理画面を開きます。
 *
 * @function manage
 * @param {"users"|"groups"|"roles"|"members"} section - 操作する管理対象。
 * @returns {Promise<void>} 管理画面の初期表示の完了。
 */
async function manage(section) {
  if (mobile.matches) sidebar(false);
  await openAdmin(section, project, { api, inform, refresh: start, user: info.user });
}

for (const button of document.querySelectorAll("[data-manage]")) {
  button.onclick = () => manage(button.dataset.manage);
}
const passwordForm = document.querySelector("#password-form");
const tokenForm = document.querySelector("#token-form");
const tokenResult = document.querySelector("#token-result");
document.querySelector("#actor").onclick = () => {
  if (mobile.matches) sidebar(false);
  document.querySelector("#personal-name").textContent = info.actor + "（" + info.user.login + "）";
  document.querySelector("#token-status").textContent = info.mcpEnabled
    ? (info.mcpWrite ? "自分の権限の範囲で更新できます。" : "読み取り専用です。") +
      "再発行すると以前のトークンは失効します。接続先で BLUEMINE_MCP_TOKEN に設定してください。"
    : "MCP は無効です。発行するには conf/mcp.toml の設定を変更して再起動してください。";
  tokenForm.querySelector('[value="issue"]').disabled = !info.mcpEnabled;
  personal.querySelectorAll(".error").forEach(el => { el.textContent = ""; });
  personal.showModal();
};
personal.onclose = () => {
  passwordForm.reset();
  tokenForm.reset();
  tokenResult.hidden = true;
  tokenResult.querySelector("input").value = "";
};
onSubmit(passwordForm, async ({ password, newPassword, confirm }) => {
  if (newPassword !== confirm) throw new Error("確認用パスワードが一致しません。");
  await api("me/password", "POST", { password, newPassword });
  personal.close();
  await start();
  inform("パスワードを変更しました。");
});
onSubmit(tokenForm, async ({ password }, submitter) => {
  if (!submitter) return;
  const issue = submitter.value === "issue";
  if (!confirm(issue ? "以前のトークンを無効にして新しく発行しますか？" : "現在のトークンを失効させますか？")) return;
  const result = await api("me/token", "POST", { password, issue });
  tokenForm.reset();
  tokenResult.hidden = !issue;
  tokenResult.querySelector("input").value = result.token;
  if (!issue) {
    personal.close();
    inform("トークンを失効させました。");
  }
});

// ----------------------------------------

document.querySelector("#create-first-project").onclick = () => editProject();
onSubmit(document.querySelector("#project-form"), saveProject);
document.querySelector("#add-project").onclick = () => editProject();
document.querySelector("#edit-project").onclick = () => editProject(project);
document.querySelector("#add-issue").onclick = () => openIssue(0);
document.querySelector("#refresh").onclick = () => start().then(() => inform("更新しました。")).catch(e => inform(e.message));
document.querySelector("#toggle").onclick = () => sidebar(!workspace.classList.contains("expanded"));
document.querySelector("#shade").onclick = () => sidebar(false);
mobile.onchange = () => sidebar(!mobile.matches);
sidebar(!mobile.matches);

for (const button of document.querySelectorAll(".dismiss")) {
  button.onclick = () => button.closest("dialog").close();
}
for (const dialog of [issueDialog, projectDialog]) {
  dialog.oncancel = event => {
    if (dialog.inert) event.preventDefault();
  };
}

options(filters.elements.kind, { "": "種別", ...kinds });
options(filters.elements.priority, { "": "優先度", ...priorities });
options(filters.elements.status, { "": "状態", ...statuses });
filters.oninput = draw;
filters.onsubmit = event => event.preventDefault();
document.querySelector("#mine").onclick = () => {
  filters.elements.assignee.value = filters.elements.assignee.value === "mine" ? "" : "mine";
  draw();
};
document.querySelector("#clear-filters").onclick = () => {
  filters.reset();
  draw();
};

// ----------------------------------------

options(editor.elements.kind, kinds);
options(editor.elements.priority, priorities);
options(editor.elements.status, statuses);
editor.oninput = () => { dirty = true; };
issueDialog.onclose = () => {
  editing = undefined;
  attach();
  address();
};
document.querySelector("#add-check").onclick = () => addCheck().focus();
editor.elements.template.onchange = event => {
  const template = info.templates[event.target.value];
  if (!template) return;
  if ((editor.elements.title.value || editor.elements.description.value || checks.children.length) &&
    !confirm("件名・説明・種別・チェックリストをテンプレートの内容に置き換えますか？")) {
    event.target.value = "";
    return;
  }
  editor.elements.kind.value = template.kind;
  editor.elements.title.value = template.title;
  editor.elements.description.value = template.description;
  checks.replaceChildren();
  for (const text of template.checks || []) addCheck({ text });
  editor.elements.title.focus();
};

onSubmit(editor, async values => {
  if (editing && (attachment || comment.elements.body.value.trim() || comment.elements.minutes.value)) {
    throw new Error("未送信の作業記録があります。「記録する」で送信するか、入力を消してから保存してください。");
  }
  delete values.template;
  values.parentId = Number(values.parentId);
  values.assigneeGroupId = values.assignee.startsWith("g:") ? Number(values.assignee.slice(2)) : 0;
  const selected = values.assignee;
  values.assignee = selected.startsWith("@") || selected.startsWith("~") ? selected.slice(1) : "";
  values.assigneeUserId = selected.startsWith("@") ? (project.memberIds[values.assignee] || 0) : 0;
  values.checks = Array.from(checks.children, row => ({
    text: row.children[1].value, done: row.children[0].checked,
  }));
  const original = editing;
  const saved = original
    ? await api("issues/" + original.id, "PUT", { ...values, projectId: project.id, version: original.version })
    : await api("projects/" + project.id + "/issues", "POST", values);
  issueDialog.close();
  replaceIssue(saved);
  inform("#" + saved.id + (original ? " を更新しました。" : " を作成しました。"));
});

onSubmit(comment, async values => {
  const issue = editing;
  if (attachment) {
    const data = new FormData();
    data.set("image", attachment);
    data.set("body", values.body);
    data.set("minutes", values.minutes || "0");
    await api("issues/" + issue.id + "/images", "POST", data);
  } else {
    await api("issues/" + issue.id + "/events", "POST", { body: values.body, minutes: Number(values.minutes) });
  }
  if (editing !== issue) return;
  attach();
  comment.reset();
  await loadEvents(issue);
  tree = indexTree(issues);
  const pendingParent = editor.elements.parentId.value;
  relatives(tree, issue.id, issue.parentId, jump, can("create"));
  editor.elements.parentId.value = pendingParent;
  draw();
});

start().catch(e => {
  if (!login.hidden) return;
  entry.hidden = false;
  const retry = node("button", "button is-link mt-3", "再読み込み");
  retry.onclick = () => location.reload();
  document.querySelector(".intro").append(node("p", "help is-danger", e.message), retry);
});
