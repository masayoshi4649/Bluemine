import { avatar, icon, node } from "./views.js";

const sections = {
  users: ["ユーザー管理", "ユーザー"],
  roles: ["ロール管理", "ロール"],
  groups: ["グループ管理", "グループ"],
  members: ["プロジェクト参加者", "参加者"],
};

const permissions = {
  view: "閲覧", project: "プロジェクトの編集", members: "参加者の管理",
  create: "チケットの作成", edit: "チケットの編集・移動",
  comment: "コメントの追加", time: "作業時間の記録", attach: "画像の添付",
};

// ----------------------------------------

/**
 * button はフォームを送信しない操作ボタンを作ります。
 *
 * @function button
 * @param {string} id - 要素の識別子。一覧の繰り返し要素では空文字列。
 * @param {string} cls - 表示用のクラス。
 * @param {...(Node|string)} content - ボタンに表示する内容。
 * @returns {HTMLButtonElement} 作成したボタン。
 */
function button(id, cls, ...content) {
  const control = node("button", cls, ...content);
  control.type = "button";
  if (id) control.id = id;
  return control;
}

/**
 * controlField は入力欄とラベルを関連付け、補足説明を入力欄と同じまとまりに置きます。
 *
 * @function controlField
 * @param {HTMLElement} parent - 入力欄の追加先。
 * @param {HTMLInputElement|HTMLSelectElement} input - 送信項目名を設定した入力欄。
 * @param {string} label - 入力欄の見出し。
 * @param {string} [help] - 入力方法の補足説明。省略時は表示しません。
 * @returns {void} 返り値はありません。
 */
function controlField(parent, input, label, help) {
  input.id = "admin-input-" + input.name;
  const caption = node("label", "label", label);
  caption.htmlFor = input.id;
  const control = input.tagName === "SELECT" ? node("div", "select is-fullwidth", input) : input;
  const field = node("div", "field", caption, node("div", "control", control));
  if (help) {
    const hint = node("p", "help", help);
    hint.id = input.id + "-help";
    input.setAttribute("aria-describedby", hint.id);
    field.append(hint);
  }
  parent.append(field);
}

/**
 * field は編集用の入力欄とそのラベルを追加します。
 *
 * @function field
 * @param {HTMLElement} parent - 追加先。
 * @param {string} name - 送信項目名。
 * @param {string} label - 入力欄の見出し。
 * @param {string} value - 初期値。
 * @param {string} [help] - 入力方法の補足説明。省略時は表示しません。
 * @returns {HTMLInputElement} 追加した入力欄。
 */
function field(parent, name, label, value, help) {
  const input = node("input", "input");
  input.name = name;
  input.value = value;
  input.required = true;
  input.maxLength = 80;
  input.autocomplete = "off";
  controlField(parent, input, label, help);
  return input;
}

/**
 * choiceGroup は選択肢を見出し付きでまとめ、画面幅に応じて列数を調整します。
 *
 * @function choiceGroup
 * @param {HTMLElement} parent - 選択肢の追加先。
 * @param {string} label - 選択肢全体の見出し。
 * @returns {HTMLElement} 個別のチェック欄を追加する領域。
 */
function choiceGroup(parent, label) {
  const choices = node("div", "control grid is-col-min-9");
  parent.append(node("fieldset", "field mt-5", node("legend", "label", label), choices));
  return choices;
}

/**
 * choice はチェック欄と選択肢の名前を一緒に配置します。
 *
 * @function choice
 * @param {HTMLElement} parent - 追加先。
 * @param {string} name - 送信項目名。
 * @param {string|number} value - 権限の識別子または対象の番号。
 * @param {string} label - 選択肢の表示名。
 * @param {boolean} checked - 初期状態で選択されている場合は真。
 * @param {boolean} [locked] - 真なら変更不可。省略時は変更可能。
 * @returns {void} 返り値はありません。
 */
function choice(parent, name, value, label, checked, locked = false) {
  const input = node("input", "");
  input.name = name;
  input.type = "checkbox";
  input.value = String(value);
  input.checked = checked;
  input.disabled = locked;
  const caption = node("label", "checkbox is-flex is-align-items-center is-gap-1 py-1", input, label);
  if (locked) caption.classList.add("has-text-text");
  parent.append(caption);
}

/**
 * selected は変更できない必須項目を含めて選択済みの値を読み取ります。
 *
 * @function selected
 * @param {HTMLElement} root - 選択欄を含む要素。
 * @param {string} name - 対象の項目名。
 * @returns {string[]} チェックされた値。未選択なら空配列。
 */
function selected(root, name) {
  return Array.from(root.querySelectorAll('input[name="' + name + '"]:checked'), input => input.value);
}

// ----------------------------------------

/**
 * membershipOptions は本人と上位権限の利用者を保護し、付与できるロールの番号を整理します。
 * グループ番号とユーザー番号は別々に扱います。
 *
 * @function membershipOptions
 * @param {object} data - 参加者、変更できないユーザー番号、ロールを含む管理一覧。
 * @param {object} project - 操作者の実効権限を含むプロジェクト。
 * @param {object} user - 操作中のユーザー。
 * @returns {object} 変更不可のユーザーと付与可能なロールの集合を加えた管理一覧。
 */
function membershipOptions(data, project, user) {
  const lockedUsers = new Set(data.lockedUserIds);
  if (!user.admin) lockedUsers.add(user.id);
  const rights = new Set(project.permissions);
  const allowedRoles = new Set();
  for (const role of data.roles) {
    if (user.admin || data.manageGroups || (role.id !== 1 && role.permissions.every(key => rights.has(key)))) {
      allowedRoles.add(role.id);
    }
  }
  return { ...data, lockedUsers, allowedRoles };
}

/**
 * entries は一覧用の各項目に説明と編集の可否を付けます。
 * プロジェクトではユーザーとグループの直接参加を区別します。
 *
 * @function entries
 * @param {string} section - 管理対象の区分。
 * @param {object|object[]} data - 一覧の API 応答。参加者には操作可能な範囲を含めます。
 * @returns {object[]} 表示名、補足、種別、編集用の情報を含む一覧。
 */
function entries(section, data) {
  if (section === "users") {
    return data.map(user => ({
      ...user, kind: "user",
      detail: user.login + (user.admin ? " ・ システム管理者" : user.canCreate ? " ・ プロジェクト作成可" : ""),
    }));
  }
  if (section === "roles") {
    return data.map(role => ({
      ...role, kind: "role", locked: role.id === 1,
      detail: role.permissions.map(key => permissions[key]).join("、"),
    }));
  }
  if (section === "groups") {
    return data.groups.map(group => ({ ...group, kind: "group", detail: (group.userIds?.length || 0) + "人" }));
  }

  // ----------------------------------------

  const roles = new Map(data.roles.map(role => [role.id, role.name]));
  const users = new Map(data.users.map(user => [user.id, user]));
  const groups = new Map((data.groups || []).map(group => [group.id, group]));
  const items = [];
  for (const link of [...data.memberships, ...(data.groupMemberships || [])]) {
    const group = Boolean(link.groupId);
    const source = group ? groups.get(link.groupId) : users.get(link.userId);
    if (!source) continue;
    const locked = group ? !data.manageGroups : data.lockedUsers.has(link.userId) ||
      link.roleIds.some(id => !data.allowedRoles.has(id));
    items.push({
      ...source, kind: group ? "group" : "user", locked,
      removeOnly: !locked && !group && !source.active,
      roleIds: link.roleIds, detail: link.roleIds.map(id => roles.get(id)).join("、"),
    });
  }
  return items;
}

/**
 * directory は検索欄、追加ボタン、編集可能な一覧を作ります。
 *
 * @function directory
 * @param {string} section - 管理対象の区分。
 * @param {object|object[]} data - 一覧の API 応答。参加者には操作可能な範囲を含めます。
 * @param {number} self - 操作中のユーザー番号。
 * @param {Function} edit - 選択した項目の編集画面を開く関数。
 * @returns {HTMLElement} 管理対象の一覧画面。
 */
function directory(section, data, self, edit) {
  const items = entries(section, data);
  const search = node("input", "input");
  search.type = "search";
  search.size = 14;
  search.placeholder = section === "users" ? "表示名・ログイン名で検索" : "名前で検索";
  search.setAttribute("aria-label", search.placeholder);
  const lens = icon("search");
  lens.classList.add("is-left", "p-3");
  const searchField = node("div", "control has-icons-left is-expanded", search, lens);
  const actions = node("div", "buttons is-gap-1 is-flex-grow-1");
  const toolbar = node("div", "field is-grouped is-grouped-multiline is-gap-1", searchField, actions);
  const count = node("p", "help mb-2");
  count.setAttribute("aria-live", "polite");
  const list = node("div", "panel is-flex is-flex-direction-column");
  const panel = node("section", "", toolbar, count, list);
  const addClass = "button is-flex-grow-1 is-size-7-mobile";
  const addLabel = (section === "members" ? "ユーザー" : sections[section][1]) + "を追加";
  const add = button("admin-add", addClass + " is-link", icon("plus"), node("span", "", addLabel));
  add.onclick = () => edit({ kind: section === "members" ? "user" : section.slice(0, -1) });
  actions.append(add);
  if (section === "members" && data.manageGroups) {
    const group = button("admin-add-group", addClass + " is-link is-soft", icon("plus"), node("span", "", "グループを追加"));
    group.onclick = () => edit({ kind: "group" });
    actions.append(group);
  }

  // ----------------------------------------

  /**
   * filter は検索条件に合う項目だけを表示し、結果件数を知らせます。引数はありません。
   *
   * @function filter
   * @returns {void} 返り値はありません。
   */
  function filter() {
    const query = search.value.trim().toLowerCase();
    const fragment = document.createDocumentFragment();
    let total = 0;
    for (const item of items) {
      if (!(item.name + " " + (item.login || "")).toLowerCase().includes(query)) continue;
      total++;
      const label = node("span", "is-flex-grow-1", node("strong", "", item.name), node("span", "is-block is-size-7", item.detail));
      const mark = item.kind === "user" ? avatar(item.name) : icon(item.kind === "group" ? "folder" : "task");
      const row = button("", "panel-block admin-row is-clickable has-text-left is-gap-1", mark, label);
      row.dataset.id = item.id;
      row.dataset.kind = item.kind;
      const tag = "tag is-link is-soft";
      if (item.kind === "user" && item.id === self) row.append(node("span", tag, "自分"));
      if (item.kind === "group" && section === "members") row.append(node("span", tag, "グループ"));
      if (section === "roles" && item.locked) row.append(node("span", tag, "固定"));
      if (item.active === false) row.append(node("span", "tag is-danger is-soft", "無効"));
      const action = item.locked ? "詳細" : item.removeOnly ? "除外のみ" : "編集";
      row.append(node("span", "admin-edit icon-text has-text-link-on-scheme is-size-7 is-flex-shrink-0", action, icon("chevron")));
      row.onclick = () => edit(item);
      fragment.append(row);
    }
    count.textContent = query ? total + " / " + items.length + "件" : total + "件";
    if (!total) fragment.append(node("p", "panel-block", query ? "一致する項目がありません。" : "まだ登録されていません。"));
    list.replaceChildren(fragment);
  }
  search.oninput = filter;
  filter();
  return panel;
}

// ----------------------------------------

/**
 * userFields はログイン情報と全体の権限を編集する欄を作ります。
 *
 * @function userFields
 * @param {HTMLFormElement} form - 入力欄の追加先。
 * @param {object} item - ユーザー情報。新規追加では番号を持ちません。
 * @param {number} self - 操作中のユーザー番号。
 * @returns {void} 返り値はありません。
 */
function userFields(form, item, self) {
  const own = item.id === self;
  const names = node("div", "grid is-col-min-9");
  const login = field(names, "login", "ログイン名", item.login || "",
    item.id ? "" : "半角英数字で始め、半角英数字と . _ - を使えます。");
  login.readOnly = Boolean(item.id);
  login.spellcheck = false;
  field(names, "name", "表示名", item.name || "");
  form.append(names);
  if (!own) {
    const password = field(form, "password", item.id ? "新しいパスワード" : "パスワード", "",
      "8〜72 バイトで入力してください。" + (item.id ? "空欄の場合は変更しません。" : ""));
    password.type = "password";
    password.autocomplete = "new-password";
    password.required = !item.id;
    password.removeAttribute("maxlength");
  }
  const choices = choiceGroup(form, "アカウント設定");
  choice(choices, "active", "active", "アカウントを有効にする", item.active ?? true, own);
  choice(choices, "admin", "admin", "システム管理者", item.admin ?? false, own);
  choice(choices, "canCreate", "canCreate", "プロジェクト作成を許可", item.canCreate ?? false);
  if (own) form.append(node("p", "help", "自分のアカウントの無効化と管理者権限の解除はできません。"));
}

/**
 * roleFields は全プロジェクトに共通するロール名と権限を表示します。
 *
 * @function roleFields
 * @param {HTMLFormElement} form - 入力欄の追加先。
 * @param {object} item - ロール情報。新規追加では閲覧だけを選択します。
 * @returns {void} 返り値はありません。
 */
function roleFields(form, item) {
  field(form, "name", "ロール名", item.name || "").readOnly = Boolean(item.locked);
  choice(form, "assignable", "assignable", "このロールのメンバーを担当にできる", item.assignable ?? true, item.locked);
  form.append(node("p", "help", "直接またはグループ経由でこのロールを持つユーザーが担当者候補になります。操作権限とは別の設定です。"));
  const choices = choiceGroup(form, "許可する操作");
  for (const [key, label] of Object.entries(permissions)) {
    choice(choices, "permissions", key, label, key === "view" || item.permissions?.includes(key), item.locked || key === "view");
  }
  form.append(node("p", "help", item.locked ? "プロジェクト管理者は固定ロールです。"
    : "閲覧はすべてのロールに必要です。変更はこのロールを使う全プロジェクトに反映されます。"));
}

/**
 * groupFields はグループ名と所属ユーザーの選択欄を作ります。
 *
 * @function groupFields
 * @param {HTMLFormElement} form - 入力欄の追加先。
 * @param {object} item - グループ情報。新規追加では未選択です。
 * @param {object[]} users - 選択できるユーザーの一覧。
 * @returns {void} 返り値はありません。
 */
function groupFields(form, item, users) {
  field(form, "name", "グループ名", item.name || "");
  choice(form, "assignable", "assignable", "このグループを担当にできる", item.assignable ?? true);
  form.append(node("p", "help", "プロジェクトがグループへの割り当てを許可し、このグループに担当可能なロールがある場合に、グループ名を担当者候補に含めます。"));
  const members = new Set(item.userIds);
  const choices = choiceGroup(form, "所属ユーザー");
  for (const user of users) {
    choice(choices, "userIds", user.id, user.name + (user.active ? "" : "（無効）"), members.has(user.id));
  }
  form.append(node("p", "help", "このグループで参加しているプロジェクトの権限が所属ユーザー全員に付与されます。"));
}

/**
 * memberFields はユーザーまたはグループに複数のロールを割り当てる欄を作ります。
 *
 * @function memberFields
 * @param {HTMLFormElement} form - 入力欄の追加先。
 * @param {object} item - 参加者情報。追加時は種別だけを指定します。
 * @param {object} data - 参加者、ロールと操作可能な範囲を含む一覧。
 * @returns {boolean} 選択できる対象がある場合は真。
 */
function memberFields(form, item, data) {
  const group = item.kind === "group";
  const label = group ? "グループ" : "ユーザー";
  if (item.id) {
    form.append(node("h3", "has-text-weight-semibold", label + "　" + item.name));
    if (item.locked) {
      form.append(node("p", "help", "この" + label + "のロール変更と参加解除はできません。"));
    } else if (item.removeOnly) {
      form.append(node("p", "help", "無効なユーザーは参加解除のみ可能です。ロールを変更するには先にアカウントを有効にしてください。"));
    }
  } else {
    if (!data.allowedRoles.size) {
      form.append(node("p", "notification", "現在の権限で付与できるロールがありません。"));
      return false;
    }
    const key = group ? "groupId" : "userId";
    const assigned = new Set((group ? data.groupMemberships || [] : data.memberships).map(link => link[key]));
    const candidates = (group ? data.groups : data.users).filter(row =>
      !assigned.has(row.id) && (group || (row.active && !data.lockedUsers.has(row.id))));
    if (!candidates.length) {
      form.append(node("p", "notification", "追加できる" + label + "がありません。"));
      return false;
    }
    const select = node("select", "");
    select.name = key;
    select.required = true;
    select.add(new Option(label + "を選択", ""));
    for (const entry of candidates) select.add(new Option(entry.name, String(entry.id)));
    controlField(form, select, label);
  }

  // ----------------------------------------

  const choices = choiceGroup(form, "ロール（複数選択可）");
  for (const role of data.roles) {
    const disabled = item.locked || item.removeOnly || !data.allowedRoles.has(role.id);
    choice(choices, "roleIds", role.id, role.name, item.roleIds?.includes(role.id), disabled);
  }
  const summary = node("p", "notification is-link is-soft is-size-7 p-3 mt-4 mb-2");
  summary.setAttribute("aria-live", "polite");
  form.append(summary);
  if (!item.locked && !item.removeOnly && data.allowedRoles.size < data.roles.length) {
    form.append(node("p", "help", "現在の権限で付与できるロールだけを選択できます。"));
  }

  /**
   * summarize は選択したロールで許可される操作をまとめて表示します。引数はありません。
   *
   * @function summarize
   * @returns {void} 返り値はありません。
   */
  function summarize() {
    const ids = new Set(selected(choices, "roleIds").map(Number));
    const granted = new Set(data.roles.filter(role => ids.has(role.id)).flatMap(role => role.permissions));
    const labels = Object.keys(permissions).filter(key => granted.has(key)).map(key => permissions[key]);
    summary.textContent = labels.length ? "選択したロールの権限　" + labels.join("、") : "ロールを 1 つ以上選択してください。";
  }
  choices.onchange = summarize;
  summarize();
  return true;
}

// ----------------------------------------

/**
 * submitAdmin は編集内容を検証し、管理対象に応じて保存を依頼します。
 *
 * @function submitAdmin
 * @param {Function} api - サーバーに送信する関数。
 * @param {string} path - 管理対象の API の経路。
 * @param {HTMLFormElement} form - 編集中のフォーム。
 * @param {object} item - 保存前の項目。新規追加では番号を持ちません。
 * @param {boolean} remove - 参加者の除外を確定する場合は真。
 * @returns {Promise<void>} 保存の完了。
 * @throws {Error} 入力が不正な場合、または通信・保存に失敗した場合。
 */
async function submitAdmin(api, path, form, item, remove) {
  const fields = form.elements;
  if (path.startsWith("projects/")) {
    const group = item.kind === "group";
    const id = item.id || Number(fields[group ? "groupId" : "userId"].value);
    const roleIds = remove ? [] : selected(form, "roleIds").map(Number);
    if (!remove && !roleIds.length) throw new Error("ロールを 1 つ以上選択してください。");
    const target = group ? path.replace(/members$/, "groups") : path;
    await api(target + "/" + id, "PUT", { roleIds, previousRoleIds: item.roleIds || [] });
    return;
  }

  // ----------------------------------------

  const body = { name: fields.namedItem("name").value.trim() };
  if (!body.name) throw new Error("名前を入力してください。");
  if (item.id) body.version = item.version;
  if (path === "users") {
    const password = fields.password?.value || "";
    const size = new TextEncoder().encode(password).length;
    if ((!item.id || password) && (size < 8 || size > 72)) {
      throw new Error("パスワードは 8〜72 バイトで入力してください。");
    }
    body.login = fields.login.value.trim();
    body.password = password;
    body.admin = fields.admin.checked;
    body.active = fields.active.checked;
    body.canCreate = fields.canCreate.checked;
  } else if (path === "roles") {
    body.assignable = fields.assignable.checked;
    body.permissions = selected(form, "permissions");
  } else {
    body.assignable = fields.assignable.checked;
    body.userIds = selected(form, "userIds").map(Number);
  }
  if (item.id) await api(path + "/" + item.id, "PUT", body);
  else await api(path, "POST", body);
}

/**
 * openAdmin は管理対象の一覧を開き、追加や編集の後に一覧とボードを更新します。
 *
 * @function openAdmin
 * @param {"users"|"roles"|"groups"|"members"} section - 一覧に表示する対象。
 * @param {object|null} project - 参加者を管理するプロジェクト。それ以外では null も指定可能です。
 * @param {{api: Function, inform: Function, refresh: Function, user: object}} actions - 通信、通知、ボードの再読み込みと操作中のユーザー。
 * @returns {Promise<void>} 一覧の初期表示の完了。読み込みに失敗した場合は通知します。
 */
export async function openAdmin(section, project, actions) {
  const previous = document.querySelector("#admin-dialog");
  if (previous?.open) return;
  previous?.remove();
  const members = section === "members";
  const path = members ? "projects/" + project.id + "/members" : section;
  const [name, subject] = sections[section];
  const title = node("h2", "modal-card-title has-text-weight-semibold", name);
  title.id = "admin-title";
  const heading = node("div", "is-flex-grow-1", title);
  if (members) heading.append(node("p", "help", project.name));
  const close = button("admin-close", "delete");
  close.setAttribute("aria-label", "閉じる");
  const head = node("header", "modal-card-head is-gap-2", heading, close);
  const status = node("p", "is-size-7", "読み込み中…");
  status.setAttribute("role", "status");
  const panel = node("div", "");
  const body = node("div", "modal-card-body", status, panel);
  const card = node("div", "modal-card", head, body);
  const dialog = node("dialog", "modal", card);
  dialog.id = "admin-dialog";
  dialog.dataset.section = section;
  dialog.setAttribute("aria-labelledby", title.id);
  close.onclick = () => dialog.close();
  dialog.onclose = () => dialog.remove();
  dialog.oncancel = event => {
    if (dialog.inert) event.preventDefault();
  };
  document.body.append(dialog);
  dialog.showModal();

  // ----------------------------------------

  let data, list;

  /**
   * display は一覧、編集、確認画面の内容と操作ボタンを切り替えます。
   *
   * @function display
   * @param {HTMLElement} content - 本文に表示する一覧、フォームまたは確認文。
   * @param {HTMLElement} [footer] - スクロール中も表示する操作欄。省略時は非表示。
   * @returns {void} 返り値はありません。
   */
  function display(content, footer) {
    panel.replaceChildren(content);
    card.querySelector(".modal-card-foot")?.remove();
    if (footer) card.append(footer);
    body.scrollTop = 0;
  }

  /**
   * load は管理一覧を再取得し、成功した操作の結果を表示します。
   *
   * @function load
   * @param {string} message - 操作結果。初期表示では空文字列。
   * @returns {Promise<void>} 一覧の描画完了。
   * @throws {Error} 一覧を取得できない場合。
   */
  async function load(message) {
    data = await actions.api(path);
    if (!dialog.open) return;
    if (members) data = membershipOptions(data, project, actions.user);
    list = directory(section, data, actions.user.id, edit);
    title.textContent = name;
    status.textContent = message;
    status.className = message ? "notification is-success is-soft is-size-7 p-3 mb-4" : "";
    display(list);
  }

  /**
   * edit は管理対象ごとに編集項目を切り替えます。
   *
   * @function edit
   * @param {object} item - 編集する項目。追加時は種別だけを指定します。
   * @returns {void} 返り値はありません。
   */
  function edit(item) {
    const origin = document.activeElement;
    const label = members && item.kind === "group" ? "参加グループ" : subject;
    title.textContent = label + (item.locked || item.removeOnly ? "の詳細" : item.id ? "を編集" : "を追加");
    status.textContent = "";
    status.className = "";
    const form = node("form", "");
    form.id = "admin-form";
    form.method = "post";
    let available = true;
    if (section === "users") userFields(form, item, actions.user.id);
    if (section === "roles") roleFields(form, item);
    if (section === "groups") groupFields(form, item, data.users);
    if (members) available = memberFields(form, item, data);

    // ----------------------------------------

    const error = node("p", "help is-danger is-size-6");
    error.setAttribute("role", "alert");
    const back = button("admin-cancel", "button", item.locked || !available ? "一覧に戻る" : "キャンセル");
    back.onclick = () => {
      title.textContent = name;
      display(list);
      origin?.focus();
    };
    const footerClass = "modal-card-foot buttons is-right mb-0";
    const footer = node("footer", footerClass, back);
    form.append(error);
    if (!item.locked && available) {
      if (!item.removeOnly) {
        const save = button("admin-save", "button is-link", item.id ? "保存" : "追加");
        save.type = "submit";
        save.setAttribute("form", form.id);
        footer.append(save);
      }
      if (members && item.id) {
        const remove = button("admin-remove", "button is-danger is-soft mr-auto", "除外");
        remove.onclick = () => {
          const confirm = button("admin-confirm-remove", "button is-danger", "除外する");
          const cancel = button("", "button", "キャンセル");
          const warning = node("p", "notification is-danger is-soft", item.name + " をこのプロジェクトから除外しますか？");
          cancel.onclick = () => {
            display(form, footer);
            remove.focus();
          };
          confirm.onclick = () => saveChanges(true);
          display(warning, node("footer", footerClass, cancel, confirm));
          cancel.focus();
        };
        footer.prepend(remove);
      }
    }
    form.onsubmit = event => {
      event.preventDefault();
      if (!item.locked && !item.removeOnly && available) saveChanges(false);
    };
    display(form, footer);
    const first = form.querySelector("input:not(:disabled):not([readonly]), select") || back;
    first.focus({ preventScroll: true });

    // ----------------------------------------

    /**
     * saveChanges は二重送信を防ぎ、再読み込みの失敗と保存の失敗を区別します。
     *
     * @function saveChanges
     * @param {boolean} remove - 参加者を除外するときは真。
     * @returns {Promise<void>} 保存結果の表示完了。
     */
    async function saveChanges(remove) {
      if (dialog.inert) return;
      const action = card.querySelector(remove ? "#admin-confirm-remove" : "#admin-save");
      action.classList.add("is-loading");
      dialog.inert = true;
      error.textContent = "";
      let saved = false;
      const message = label + (remove ? "を除外しました。" : item.id ? "を更新しました。" : "を追加しました。");
      try {
        await submitAdmin(actions.api, path, form, item, remove);
        saved = true;
        await actions.refresh();
        if (dialog.open) await load(message);
      } catch (e) {
        if (saved || !dialog.open) {
          dialog.close();
          actions.inform((saved ? message : "") + e.message);
        } else {
          if (remove) display(form, footer);
          error.textContent = e.message;
          error.scrollIntoView({ block: "nearest" });
        }
      } finally {
        action.classList.remove("is-loading");
        dialog.inert = false;
        if (saved && dialog.open) list.querySelector("input")?.focus({ preventScroll: true });
      }
    }
  }

  // ----------------------------------------

  try {
    await load("");
  } catch (e) {
    dialog.close();
    actions.inform(e.message);
  }
}
