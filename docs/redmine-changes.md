# Redmine のバージョンで変わる機能と設定

調査日　2026 年 12 月 13 日

同じ「チケット管理」でも、使っていた版、管理者の設定、個人の選択によって動作が変わります。移行前に確認したい例を、[Redmine 公式の変更履歴](https://www.redmine.org/projects/redmine/wiki/Changelog)と [Redmine.JP のリリース履歴](https://redmine.jp/releases/)から選びました。記載した版は各変更を確認できたリリースです。機能全体の初出や最新の修正版を示すものではありません。

調査対象は公開のリリース情報、利用者向け解説、製品紹介です。Redmine 本体とプラグインのソースコードや差分は参照していません。各節の「移行時」は確認の提案です。設定の変更だけで保存済みデータが更新・削除されるか、資料で確認できない場合はその旨を記しました。

全体の[標準機能との対応](redmine-coverage.md)と、Bluemine の[グループへのチケット割り当て](group-assignment.md)も参照してください。以下の未採用項目は実装予定を示しません。

## 1. チケットと権限

### グループ参加と複数ロール

- **Redmine**　[0.9.0 RC の変更履歴](https://www.redmine.org/projects/redmine/wiki/Changelog_0_9)にユーザーグループと、同じ案件で 1 人に複数のロールを付ける機能が載っています。[3.1.0 の変更履歴](https://www.redmine.org/projects/redmine/wiki/Changelog_3_1)（#19707）では、参加者管理の対象ロールを制限できるようになりました。[Redmine.JP のメンバー解説](https://redmine.jp/glossary/m/member/)によると、兼任時は各ロールで許可される操作を合わせて使えます。
- **移行時**　あるロールの編集権限を外した後、ほかのロールや所属グループから編集権限を得ていないか確認します。グループ経由の参加、担当者の指定、更新の購読は別々の機能です。
- **Bluemine**　グループ参加と複数ロールを採用しています。参加者を管理する人が付与できるロールには[権限上の制限](operations.md#個人またはグループを参加させる)があります。任意のロールごとに管理対象の一覧を定義する設定はありません。

### ワークフローと入力制限

- **Redmine**　[2.1.0 の変更履歴](https://www.redmine.org/projects/redmine/wiki/Changelog_2_1)（#703、#3521）にフィールドの必須指定と変更権限が追加されています。[ワークフローの設定](https://redmine.jp/tech_note/first-step/admin/workflow/)で、ロール・トラッカー・ステータスに応じて入力規則を変えられます。ステータスの遷移先を制限する設定も別にあります。
- **移行時**　必須指定を解除しても、項目そのものが必須の場合があります。例えば必須の題名を読み取り専用にすると起票できない場合があるため、起票時と更新時を分けて確認します。[Redmine.JP の注意事項](https://redmine.jp/tech_note/field-required-or-readonly-by-tracker-role-status/)
- **Bluemine**　起票・編集などの操作単位でロールを判定します。状態遷移や項目ごとの入力規則の設定は未採用です。承認者だけが完了にできる運用は現状の権限だけでは再現できません。

### 親の日程・優先度・進捗率

- **Redmine**　[3.1.0 の変更履歴](https://www.redmine.org/projects/redmine/wiki/Changelog_3_1)（#5490、#11253）では、親の値を子から独立させる選択肢と、一覧で子の作業時間を含める集計が別の変更として記録されています。[親の値の算出設定](https://blog.redmine.jp/articles/3_1/parent-task-attributes-independent/)で連動を選ぶと、日程は最も早い開始日から最も遅い期日まで、優先度は最も高い値になります。進捗率は見積工数を重みとする集計のほか、ステータスとの連動設定も影響します。[各項目の算出方法](https://redmine.jp/faq/issue/cannot-update-some-fields-of-parent-issues/)
- **移行時**　独立に変更すると親自身の予定を編集できます。切り替え時に以前手入力した日付が復元されるかは未確認です。移行前に親の予定と子の期間を個別に控え、時間の集計では親の合計と子の実績を二重に加算しないようにします。
- **Bluemine**　親自身の日程と優先度は独立しています。[ガントチャート](gantt.md)に子孫全体の期間と完了件数を別に表示します。子孫の集計線は親の日程を書き換えません。見積工数による進捗率の算出や連動方式の切り替えは未採用です。

## 2. 画面と入力項目

### ガントチャートの開閉と表示項目

- **Redmine**　[4.1.0 の変更履歴](https://www.redmine.org/projects/redmine/wiki/Changelog_4_1)（#6417、#27672、#31373）には階層の開閉、選択した列の表示、前後の月への移動が記載されています。プロジェクト・バージョン・親チケットの単位で折りたためます。[4.1 の操作例](https://blog.redmine.jp/articles/4_1/new-features-p1/)
- **移行時**　行の折りたたみ、列の表示選択、プロジェクトでのモジュールの有効化、利用者の閲覧権限を区別します。表示されないときには、絞り込みや日付の入力状況も確認します。[ガントチャートの利用条件とオプション](https://hosting.redmine.jp/startup/manual/gantt-chart/)
- **Bluemine**　親子の開閉を採用しています。非表示の子孫も期間と完了件数の集計に含みます。ガント専用の閲覧権限やモジュール単位の停止は未採用です。バーのドラッグ編集は[拡張製品の調査](research.md)に基づく独自の操作です。

### 画像の貼り付けとプラグインの重複

- **Redmine**　[4.1.0 の変更履歴](https://www.redmine.org/projects/redmine/wiki/Changelog_4_1)（#3816）と [Redmine.JP の操作例](https://blog.redmine.jp/articles/4_1/new-features-p1/)の双方で、クリップボードから画像を添付できることを確認しました。[Attach image from clipboard の機能紹介](https://www.redmine.org/plugins/clipboard_image_paste)には貼り付けと切り抜きがあります。
- **移行時**　貼り付けは本体とプラグインで用途が重なります。このプラグイン自体の取り込みや、切り抜きまで標準化されたことは資料から確認できません。停止前には貼り付け、加工、既存の添付画像の表示を別々に試します。
- **Bluemine**　コメントへの画像の貼り付けを採用しています。ロールで画像添付を許可します。添付権限を外しても過去の画像を削除する操作にはなりません。[容量・形式の制限](operations.md#画像と外部連携)があり、切り抜きは未採用です。

### カスタムフィールドと進捗の表示

- **Redmine**　[4.1.0](https://www.redmine.org/projects/redmine/wiki/Changelog_4_1)（#23997、#31859、#31925）でバージョン・作業時間・プロジェクトの独自項目にロール別の表示設定が加わりました。[6.1.0](https://www.redmine.org/projects/redmine/wiki/Changelog_6_1)（#42335）では、標準の進捗率とは別の割合を表示できる形式が追加されました。[6.1 の使用例](https://blog.redmine.jp/articles/6_1/new-features/)
- **移行時**　チケットの独自項目で全プロジェクト向けの指定を外すと、利用する案件を個別に選択できます。[カスタムフィールドの設定](https://redmine.jp/guide/RedmineCustomFields/)に従い、対象案件、トラッカー、必須条件を確認します。対象外にした項目の既存値が再表示時に復元されるかは未確認です。
- **Bluemine**　項目追加は未採用です。起票テンプレートは既存項目に初期値を入れる機能です。独自の数値や表示制限が必要な場合は、移行先の項目と閲覧範囲を事前に検討します。

### リアクションの全体設定

- **Redmine**　[6.1.0 の変更履歴](https://www.redmine.org/projects/redmine/wiki/Changelog_6_1)（#42630）でチケット、コメント、ニュース、フォーラムにリアクションが加わりました。初期状態では有効で、管理画面の全般設定で無効化できます。[リアクションの利用と設定](https://redmine.jp/glossary/r/reaction/)
- **移行時**　無効化後も以前の反応が保存され、再有効化後に再表示されるかは未確認です。反応を確認済みの目印にしている案件では、停止前に確認状況を記録します。
- **Bluemine**　リアクションは未採用です。確認者や確認日時を残す場合はコメントを使えます。

## 3. 購読と通知

ウォッチャーの登録、誰を自動登録するか、どの通知をメールで受けるかは別の設定です。自動登録だけでも次のように段階的に増えています。

| Redmine の版と公式変更履歴 | 変更と設定の単位 | 運用への影響 |
| --- | --- | --- |
| [4.2.0](https://www.redmine.org/projects/redmine/wiki/Changelog_4_2) #4511、#33329 | [グループ単位のウォッチャー追加と閲覧権限の確認](https://blog.redmine.jp/articles/4_2/new-features/) | ウォッチャーであっても閲覧権限を失った利用者には通知されません。 |
| [5.1.0](https://www.redmine.org/projects/redmine/wiki/Changelog_5_1) #38238 | [自分が起票したチケットの自動購読](https://blog.redmine.jp/articles/5_1/new-features/) | 起票者が自身を登録する手間を省けます。 |
| [6.1.0](https://www.redmine.org/projects/redmine/wiki/Changelog_6_1) #42880 | [新規ユーザーの自動購読の既定値](https://redmine.jp/faq/issue/auto-watch/)を管理者が変更可能 | 新規利用者の初期設定と既存利用者の個人設定を分けて確認します。 |
| [7.0.0](https://www.redmine.org/projects/redmine/wiki/Changelog_7_0) #2716、#37978 | [担当になった時の自動購読と、購読対象だけを受け取るメール設定](https://blog.redmine.jp/articles/7_0/new-features/) | 別の人へ引き継いだ後も、元の担当者はウォッチャーとして経過を追えます。 |
| [7.0.3](https://www.redmine.org/projects/redmine/wiki/Changelog_7_0) #44680 | 起票時から担当者が指定されていた場合に、自動購読の対象から漏れる不具合を修正 | 後から担当者を変更する場合と、最初から担当者を指定する場合の両方を試します。 |

**移行時**　自動登録をオフにすると既存の購読も一括解除されるかは未確認です。個別の購読状態とメールの受信条件を別々に確認します。

**Bluemine**　ウォッチャーとメール送信は未採用です。担当者の設定、グループ参加、コメントの追記をしても通知メールは送られません。

## 4. 認証と外部連携

### 二要素認証と対象者

- **Redmine**　[4.2.0](https://www.redmine.org/projects/redmine/wiki/Changelog_4_2)（#1237）で二要素認証を導入し、[5.0.0](https://www.redmine.org/projects/redmine/wiki/Changelog_5_0)（#31920、#35439、#35001）で対象を管理者や特定グループに絞った必須化が可能になりました。同じ版で、二要素認証を有効にした利用者のユーザー名・パスワードによる API 認証も制限されています。[二要素認証の運用](https://redmine.jp/tech_note/two-factor-authentication/)
- **移行時**　組織としての必須条件を外す操作と、本人が登録済みの認証手段を解除する操作を区別します。対象グループの変更時は再ログイン、復旧手段、外部連携への影響も確認します。
- **Bluemine**　追加の認証要素は未採用です。Web のログインはパスワードを使います。MCP の個人トークンは外部連携用で、ログインの二要素認証を代替しません。

### 重要操作のパスワード再確認

- **Redmine**　[7.0.0 の変更履歴](https://www.redmine.org/projects/redmine/wiki/Changelog_7_0)（#44052）で、重要な設定操作前にパスワードを再確認する機能が既定で有効になりました。従来からある機能の既定値の変更です。[Redmine.JP の設定解説](https://blog.redmine.jp/articles/7_0/new-features/)
- **移行時**　旧環境で明示的に無効化していた場合と設定を省略した場合を分け、実際にどの操作で再確認されるか検証します。
- **Bluemine**　本人のパスワード変更と MCP トークンの発行・失効で現在のパスワードを確認します。管理操作全般を対象にする一括設定はありません。

### 外部アプリへのアクセス許可

- **Redmine**　[6.1.0 の変更履歴](https://www.redmine.org/projects/redmine/wiki/Changelog_6_1)（#24808）で API アプリ向けの OAuth 2.0 提供機能が加わりました。[6.1 の設定例](https://blog.redmine.jp/articles/6_1/new-features/)では REST サービスの有効化、アプリ登録、利用者の許可が区別されています。
- **移行時**　サービス全体を停止する前に利用中のアプリを一覧にし、個別の利用許可の取り消しで済むか確認します。サービス停止時の発行済みトークンの扱いは未確認です。
- **Bluemine**　OAuth 2.0 による権限委譲は未採用です。[MCP の設定](mcp-tools.md)では、サーバーの有効化、書き込みの許可、個人トークンの発行・失効、案件ごとの操作権限を別々に管理します。書き込みをオフにしても読み取りツールは利用できます。
