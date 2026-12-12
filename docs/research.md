# Redmine 本体とプラグインの機能調査

調査日　2026年12月13日

Bluemine でどの業務を支えるかを検討するため、Redmine の利用者向けガイド、公式プラグイン一覧、提供元の製品紹介を調べた。本体・プラグインともソースコードは参照していない。各表のリンクは該当する機能の説明を指す。

以下は調査対象の製品でできることと、そこから考えられる利用例をまとめたもの。Bluemine の実装範囲は[標準機能の対応表](redmine-coverage.md)、[バージョン別の調査](redmine-changes.md)、[グループの参加と担当の違い](group-assignment.md)に記載する。全機能の再現や既存プラグインとの互換性は目標に含めない。

## Redmine 本体で扱う業務

[公式の機能一覧](https://www.redmine.org/projects/redmine/wiki/Features) では、プロジェクトを単位としてチケット、日程、作業時間、資料を管理できる。特に、担当者が日々更新するチケットを計画や集計にも使える点に着目した。

| 業務と出典 | 公開資料で確認した機能 | 利用例 |
| --- | --- | --- |
| [プロジェクト管理](https://www.redmine.org/projects/redmine/wiki/Features) | 複数のプロジェクトを階層化し、公開範囲や使う機能を個別に設定する。 | 製品開発と顧客向けの保守窓口を分ける。 |
| [役割と権限](https://www.redmine.org/projects/redmine/wiki/RedmineRoles) | 同じ人に案件ごとに異なる役割を割り当て、チケットや工数の閲覧範囲を指定する。 | 他部署の協力者に担当分だけを開示する。 |
| [チケットの登録と更新](https://www.redmine.org/projects/redmine/wiki/RedmineIssues) | 種別を指定して起票し、やり取りを記録する。親子関係、重複、作業の前後関係を表現し、更新の通知先を指定できる。 | 不具合の調査と修正を分担し、変更を報告者に知らせる。 |
| [ワークフローと入力項目](https://www.redmine.org/projects/redmine/wiki/Features) | 種別と役割に応じて可能な状態変更を定義し、日付や選択肢などの項目を追加する。 | 修正後の最終確認を検証担当に任せ、確認環境を記録する。 |
| [一覧と検索](https://www.redmine.org/projects/redmine/wiki/RedmineIssueList) | 条件と表示列を保存して共有できる。複数チケットの一括編集にも対応する。 | 朝会で未完了の不具合を確認し、担当者をまとめて変更する。 |
| [ガントチャート](https://www.redmine.org/projects/redmine/wiki/RedmineGantt)・[カレンダー](https://www.redmine.org/projects/redmine/wiki/Features) | 開始日や期日をもとに期間や予定日を表示する。 | 検証期間の重なりや納期の集中を探す。 |
| [ロードマップ](https://www.redmine.org/projects/redmine/wiki/RedmineRoadmap) | 対象バージョン別に期日、進捗、関連チケットをまとめる。 | リリース前に残作業を特定する。 |
| [作業時間](https://www.redmine.org/projects/redmine/wiki/RedmineTimeTracking) | チケットまたはプロジェクトに作業者、実績時間、活動区分、コメントを記録する。 | 見積もりと実績の差を振り返る。 |
| [情報共有と外部連携](https://www.redmine.org/projects/redmine/wiki/Features) | プロジェクトごとの Wiki、フォーラム、ファイル共有、メール通知、リポジトリ閲覧、LDAP 認証を備える。 | 作業手順を共有し、更新に気づけるようにする。 |

## プラグインが補う業務

知名度の目安として、調査時に [Redmine 公式ディレクトリの評価上位欄](https://www.redmine.org/plugins) に掲載されていた 10 件を選んだ。さらに、定型作業の入口となる Issue Templates を加えた。表の件数は利用者の評価投稿数で、導入数や利用率は推計していない。紹介されている機能には有償版限定のものもある。

| プラグインと出典 | 評価件数 | 公開資料で確認した機能 | 利用例 |
| --- | ---: | --- | --- |
| [Agile](https://www.redmine.org/plugins/redmine_agile) | 142 | チケットをカードで表示・移動し、スプリントへの割り当てや残作業の推移を確認する。 | 朝会中に担当と進捗を更新する。 |
| [Checklists](https://www.redmine.org/plugins/redmine_checklists) | 133 | チケットに小さな確認項目を追加して完了を記録する。ひな形の再利用や変更履歴にも対応する。 | リリース前の確認漏れを防ぐ。 |
| [Kanban (Agile) board](https://www.redmine.org/plugins/redmine_kanban) | 90 | ボードで絞り込みや状態変更を行い、作業を妨げる要因や同時進行数の上限を表示する。 | レビュー待ちの集中を把握する。 |
| [Advanced checklists](https://www.redmine.org/plugins/redmine_advanced_checklists) | 81 | 確認項目ごとに担当と期日を割り当て、並べ替えやコメントの記録ができる。 | 複数人で点検作業を分担する。 |
| [Redmine Outlook Add-in](https://www.redmine.org/plugins/redmine-outlook-addin) | 76 | Outlook とチケットや予定、連絡先などを同期する。 | メールを確認しながら関連作業を追う。 |
| [CRM](https://www.redmine.org/plugins/redmine_contacts) | 74 | 顧客の連絡先、商談、対応メモ、関連ファイルを管理する。 | 商談を引き継ぐ際に過去の対応を確認する。 |
| [Attach image from clipboard](https://www.redmine.org/plugins/clipboard_image_paste) | 68 | コピーした画像を貼り付け、切り抜いて添付する。 | 不具合が現れた画面を報告に添える。 |
| [Hide Sidebar](https://www.redmine.org/plugins/sidebar_hide) | 59 | サイドバーを折りたたむ。 | 小さな画面で一覧の表示幅を確保する。 |
| [ERPmine](https://www.redmine.org/plugins/redmine_wktime) | 56 | 工数表・経費の提出、勤怠、請求、購買、在庫、会計などを扱う。 | 案件ごとの作業時間を請求業務に利用する。 |
| [Helpdesk](https://www.redmine.org/plugins/redmine_contacts_helpdesk) | 56 | 問い合わせメールをチケットにし、対応状況やサービス水準を集計する。 | 返信が遅れている問い合わせを探す。 |
| [Issue Templates](https://www.redmine.org/plugins/redmine_issue_templates) | 34 | プロジェクトや種別に応じた起票用のひな形と入力案内を管理する。 | 不具合報告に再現手順、期待した結果、実際の結果をそろえる。 |

## 残した機能と使い勝手の改善

利用者の評価には業務や設定による違いがある。以下の指摘を設計上の検討材料とし、すべての利用者に当てはまる問題とは扱わない。

| 公開資料から読み取った点 | Bluemine での対応 |
| --- | --- |
| [公式ガイドの子チケットの説明](https://www.redmine.org/projects/redmine/wiki/RedmineIssues#Subtasks) では、子をさらに分割でき、階層の深さに固定上限がない。 | 同一プロジェクト内のチケットを任意の深さに分割できる。保存時に自己参照や循環を検出する。作業時間は子孫を含めて集計し、親の期日や状態は担当者が決められるようにした。 |
| [ITreview に寄せられた利用者の声](https://www.itreview.jp/products/redmine/reviews/154779) では、親と子の関係を把握しづらく、派生作業の起票先を間違えやすいと述べている。 | 階層の各行とチケット詳細から、親を選択済みの状態で子を起票できる。親候補から自分と子孫を除外する。検索時も一致した子までの経路を表示する。 |
| [テクバンの運用事例](https://blogs.techvan.co.jp/quality/redmine) は、登録が煩雑になると記録が続かなくなる点や作業を分ける必要性を挙げている。 | 件名の入力だけで登録できる。種別と優先度には初期値を用意し、ボードの列から起票するとその列の状態を引き継ぐ。共通の確認事項はテンプレートで展開する。 |
| [一覧と起票の使い勝手に関する解説](https://atsoho.com/blog/redmine-hard-to-use) には、件数が増えると担当作業や全体の進み具合を追いにくいという指摘がある。 | ボード、一覧、階層、カレンダー、ガントチャート、集計で検索条件を共有する。「自分の担当」で本人または所属グループが担当する作業を選べる。 |

## プラグインの機能を取り込んだ操作例

次の例では、追加のプラグインを配布せず、一つのチケットに対する操作として組み合わせる。

1. **起票時**に不具合報告のひな形を選ぶ。記入例を見ながら報告内容を書き、担当者と期日を設定する。
2. **作業中**は一覧とボードで同じ状態を参照する。ボードから「レビュー中」に移したときにも、詳細画面と同じ更新条件を適用する。[Agile の製品紹介](https://www.redmineup.com/pages/plugins/agile) でも、カード移動とワークフローの連動が説明されている。
3. **確認時**は「修正前に再現」「修正後に解消」「関連機能に影響なし」を個別に記録する。チェックの完了とチケット全体の完了は分けて扱う。[Checklists の製品紹介](https://www.redmineup.com/pages/plugins/checklists) にある履歴を使えば、再確認が必要な項目も追跡できる。

4. **報告時**はコメント欄に検証画面の画像を貼り付け、作業時間とまとめて保存する。狭い画面ではサイドバーを閉じて表示領域を広げる。

初版で取り込んだのは各プラグインが提供する操作の一部である。スプリント計画、画像の切り抜き、チェック項目ごとの担当者設定は含まない。メールの送受信や顧客情報、請求情報を扱う機能には、接続先や閲覧権限、保存期間など固有の運用要件がある。必要な業務と管理責任を確認してから、取り込む範囲を個別に判断する。

## ガントチャートの階層表示と日程変更

2026年12月13日、利用者向けの機能紹介と操作ガイドを追加調査した。

**Redmine 標準の階層表示**では、ガントチャート上でチケットの親子関係を確認できる。[Redmine.JP のチケットガイド](https://redmine.jp/guide/RedmineIssues/) と [Redmine 4.1 の新機能紹介](https://blog.redmine.jp/articles/4_1/new-features-p1/) によると、4.1 からプロジェクト、バージョン、親チケットの各単位で行を折りたためる。子チケットを閉じて全体を見渡し、必要な親だけを開いて作業の内訳を確認できる。

[Redmine の公開デモ](https://demo.cloud.redmine.jp/issues/gantt)では、左側で親の直下に子、その下に孫を字下げして並べ、右側では同じ高さに工程バーと状態を表示していた。まとめて見たい範囲を閉じても親の行が残るため、個々の作業と全体の日程を行き来できる。

**バーをドラッグして日程を変更する操作**は、複数のプラグインが提供している。

| 製品と出典 | 公開資料で確認した操作 |
| --- | --- |
| [Lychee ガントチャート](https://lychee-redmine.jp/plugin/schedule/gantt-chart/) | バーをドラッグして作業の開始日や期間を変更できる。 |
| [Easy Gantt](https://www.easy8.com/redmine-gantt-plugin) | ガントチャート上のドラッグで日程を調整できる。複数プロジェクトの表示では、プロジェクト全体を表すバーも移動できる。 |
| [RedmineUP Planner の操作ガイド](https://www.redmineup.com/pages/help/planner/edit-on-chart) | バー全体を左右に移動すると開始日と期日が一緒に動く。左端をドラッグすると開始日だけ、右端をドラッグすると期日だけを変更できる。 |

### Bluemine での採用範囲

[ガントチャート](gantt.md)は選択中のプロジェクトを対象に、チケット階層と同じ順序で枝を表示する。検索で親が条件から外れても、子の位置を判断できるように上位の行を残す。子の予定が親の期日を越えた場合に見比べられるよう、親が設定した期間と全子孫の期間を上下に分けた。

日程調整には、期間全体の移動と片側だけの伸縮を取り入れた。予定のないチケットは同じ画面で範囲を引いて日程を決められる。変更は操作した行だけに適用し、個別に合意した子の期限が連動して変わることを防ぐ。複数プロジェクトを横断する表示やバージョン別の集約は今回の対象に含めていない。
