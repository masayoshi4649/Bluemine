/**
 * @typedef {{start: string, due: string}} Dates
 * チケットの開始日と期日です。未設定の項目は空文字列です。
 */

const millisecondsPerDay = 86_400_000;

// ----------------------------------------

/**
 * dayNumber は時差や夏時間に左右されずに日程を計算できるよう、年月日を通算日数に変換します。
 *
 * @function dayNumber
 * @param {string} key - 0001 年から 9999 年までの年月日（YYYY-MM-DD）。
 * @returns {number} 協定世界時の 1970 年 1 月 1 日を 0 とした整数の日数。
 * @throws {RangeError} 書式が異なる場合、または指定した日が存在しない場合。
 */
export function dayNumber(key) {
  const time = Date.parse(key + "T00:00:00Z");
  if (!Number.isFinite(time) || key < "0001-01-01" || new Date(time).toISOString().slice(0, 10) !== key) {
    throw new RangeError("日付は 0001 年から 9999 年までの実在する年月日で指定してください。");
  }
  return time / millisecondsPerDay;
}

const firstDay = dayNumber("0001-01-01");
const lastDay = dayNumber("9999-12-31");

/**
 * dayKey は通算日数をチケットに保存する年月日に変換します。
 *
 * @function dayKey
 * @param {number} day - 協定世界時の 1970 年 1 月 1 日を 0 とした整数の日数。
 * @returns {string} YYYY-MM-DD 形式の年月日。
 * @throws {RangeError} 整数でない場合、または 0001 年から 9999 年の範囲を外れる場合。
 */
export function dayKey(day) {
  if (!Number.isInteger(day) || day < firstDay || day > lastDay) {
    throw new RangeError("日数は 0001 年から 9999 年までの範囲の整数で指定してください。");
  }
  return new Date(day * millisecondsPerDay).toISOString().slice(0, 10);
}

// ----------------------------------------

/**
 * editDates はガントチャート上の移動または伸縮後の日程を計算します。
 * 片方だけ設定済みのとき、移動では空欄を維持し、伸縮では設定済みの日を起点にします。
 *
 * @function editDates
 * @param {Dates} issue - 変更前の日程を持つチケット。元の値は変更しません。
 * @param {"move"|"start"|"due"} mode - 全体移動、開始日の変更、期日の変更のいずれか。
 * @param {number} delta - 変更する整数の日数。前倒しは負の数で指定します。
 * @returns {Dates} 変更後の開始日と期日。両方未設定または移動量が 0 日なら変更前と同じです。
 * @throws {RangeError} 操作、移動量、日付または期間の順序が不正な場合。
 */
export function editDates(issue, mode, delta) {
  const { start, due } = issue;
  if (!["move", "start", "due"].includes(mode) || !Number.isInteger(delta)) {
    throw new RangeError("日程の操作と整数の移動日数を指定してください。");
  }
  if ((!start && !due) || delta === 0) return { start, due };
  const left = dayNumber(start || due);
  const right = dayNumber(due || start);
  if (left > right) throw new RangeError("開始日は期日以前にしてください。");

  // ----------------------------------------

  if (mode === "move") {
    // 両端を同じ日数ずらし、年の境界でも期間の長さを維持します。
    const shift = Math.max(firstDay - left, Math.min(lastDay - right, delta));
    return { start: start ? dayKey(left + shift) : "", due: due ? dayKey(right + shift) : "" };
  }
  if (mode === "start") {
    return { start: dayKey(Math.max(firstDay, Math.min(right, left + delta))), due: dayKey(right) };
  }
  return { start: dayKey(left), due: dayKey(Math.min(lastDay, Math.max(left, right + delta))) };
}
