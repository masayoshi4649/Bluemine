# Redmine 標準機能と Bluemine の対応状況

調査日　2026年12月13日

Redmine から業務を移すときに、Bluemine で続けられる作業と、別の手段が必要になる作業を確認するための一覧です。チケットを起票して親子に分け、担当者・日程・実績を管理する流れを中心に比較しました。Wiki、フォーラム、メール通知なども含め、運用に必要な機能を業務ごとに確認できます。

[バージョンによる変更と設定](redmine-changes.md)と[グループ担当の導入と運用判断](group-assignment.md)は別ページで詳しく扱います。

## 比較範囲と読み方

今回調べた 69 項目の内訳は、実装済み 15 件、一部対応 15 件、未実装候補 37 件、意図的に対象外としたもの 2 件です。業務単位で数えており、項目ごとの規模は異なります。

[Redmine 公式の機能一覧](https://www.redmine.org/projects/redmine/wiki/Features)、[管理者ガイド](https://www.redmine.org/projects/redmine/wiki/Guide#Administrator-guide)、[利用者ガイド](https://www.redmine.org/projects/redmine/wiki/User_Guide) を基準に、個別機能の公開説明を調べました。各表の機能名から該当する説明を開けます。Redmine.JP の解説は出典に媒体名を付けました。本体とプラグインのソースコードは参照していません。Redmine の版や管理者の設定で変わる挙動があるため、特定バージョンの全設定項目や画面の一致は評価していません。

| 判定 | 意味 |
| --- | --- |
| 実装済 | 行に記載した作業を Bluemine で実行できます。 |
| 一部 | 対応する操作があります。利用できる範囲と不足する操作を右欄に記しました。 |
| 未実装候補 | 現在の機能では実行できません。導入時に必要性を確認する項目で、実装時期は未定です。 |
| 意図的対象外 | 配布方式や互換性に関する方針から、同じ仕組みを再現しません。理由を右欄に記しました。 |

## 利用者と認証

| 機能と出典 | Redmine での用途 | 判定 | Bluemine での扱い |
| --- | --- | --- | --- |
| [ログイン](https://www.redmine.org/projects/redmine/wiki/RedmineLogin) | 登録した本人として作業する | 実装済 | 初回に管理者を設定し、ログインした利用者の名前で操作を記録します。 |
| [アカウント管理](https://www.redmine.org/projects/redmine/wiki/RedmineUsers) | 管理者が利用者を登録・編集し、利用を停止・再開する | 実装済 | 管理者がアカウントを追加・更新し、利用停止と再開を切り替えられます。 |
| [管理者権限](https://www.redmine.org/projects/redmine/wiki/RedmineUsers)・[作成権限](https://www.redmine.org/projects/redmine/wiki/RedmineRoles) | システムの管理と案件の立ち上げを分担する | 実装済 | 管理者の指定とプロジェクト作成の許可を管理します。 |
| [パスワード管理](https://www.redmine.org/projects/redmine/wiki/RedmineAccounts) | 本人が変更し、失念した場合に再設定する | 一部 | 本人による変更と管理者による再設定に対応します。メールを使った本人による再発行はありません。 |
| [自己登録と有効化](https://www.redmine.org/projects/redmine/wiki/RedmineRegister) | 登録申請を受け、承認やメール確認を行う | 未実装候補 | 管理者が利用者を登録します。公開の登録窓口はありません。 |
| [二要素認証](https://www.redmine.org/projects/redmine/wiki/RedmineAccounts) | パスワードに加えて本人確認を行う | 未実装候補 | 追加の認証要素を設定する画面はありません。 |
| [LDAP 認証](https://www.redmine.org/projects/redmine/wiki/Features) | 組織の既存アカウントを使ってログインする | 未実装候補 | ディレクトリとの連携や初回認証時の自動登録はありません。 |
| [個人設定](https://www.redmine.org/projects/redmine/wiki/RedmineAccounts) | 表示言語、タイムゾーン、コメントの並びなどを個人で選ぶ | 未実装候補 | 日本語の共通画面を使います。個人別の表示設定はありません。 |
| [マイページ](https://www.redmine.org/projects/redmine/wiki/RedmineMyPage) | 自分の担当、起票、ウォッチ対象、工数をまとめる | 未実装候補 | 担当者の絞り込みは各案件で行います。案件をまたぐ個人用画面はありません。 |

## プロジェクトとアクセス制御

| 機能と出典 | Redmine での用途 | 判定 | Bluemine での扱い |
| --- | --- | --- | --- |
| [複数プロジェクト](https://www.redmine.org/projects/redmine/wiki/RedmineProjects) | 案件を分けて作成し、切り替えて管理する | 実装済 | プロジェクト名と説明を登録・編集し、案件ごとにチケットを管理します。 |
| [参加者](https://www.redmine.org/projects/redmine/wiki/RedmineProjectSettings) | 案件ごとに参加者を追加し、役割を割り当てる | 実装済 | 作成者が自動で参加します。担当者候補は参加者のうち担当可能なロールを持つ有効な利用者と、条件を満たすグループです。 |
| [ロールと権限](https://www.redmine.org/projects/redmine/wiki/RedmineRoles) | 役割ごとに操作を許可し、複数の役割を兼任する | 実装済 | 独自ロールの追加と編集ができ、複数ロールのいずれかが許可した操作を実行できます。個人と所属グループのロールを合わせて判定します。 |
| [非公開プロジェクト](https://www.redmine.org/projects/redmine/wiki/RedmineProjectSettings) | 関係者だけに案件を開示する | 実装済 | すべての案件が非公開です。システム管理者は全案件にアクセスでき、一般の利用者は参加と権限に応じて閲覧・更新できます。 |
| [グループ](https://www.redmine.org/projects/redmine/wiki/RedmineGroups) | 部署などを一括で参加させ、構成員に権限を付与する | 実装済 | システム管理者が複数の利用者をグループに登録します。グループを案件に追加し、複数のロールを割り当てられます。 |
| [グループへのチケット割り当て](https://www.redmine.org/projects/redmine/wiki/Changelog_1_3) | 部署で依頼を受け付け、後から個人へ渡す | 実装済 | [既定はオフ](group-assignment.md)。案件別に切り替えられ、グループとロールごとに候補を制限できます。本人と所属グループの担当を合わせて絞り込めます。 |
| [公開プロジェクト・システムロール](https://www.redmine.org/projects/redmine/wiki/RedmineRoles) | 参加していない利用者や匿名の訪問者にも一部の情報を公開する | 未実装候補 | 非参加者や匿名利用者向けの公開設定はありません。 |
| [チケット・工数の閲覧範囲](https://www.redmine.org/projects/redmine/wiki/RedmineRoles) | 同じ案件の中でも本人が担当したチケットや自身の作業記録だけを見せる | 未実装候補 | 案件内の個別チケットの非公開指定や、自分の記録だけを見せる設定はありません。 |
| [サブプロジェクト](https://www.redmine.org/projects/redmine/wiki/RedmineProjectSettings) | 案件自体を親子に分け、部門や製品別にまとめる | 未実装候補 | 階層化できる単位は同じ案件内のチケットです。 |
| [プロジェクトの終了・保管](https://www.redmine.org/projects/redmine/wiki/RedmineProjects) | 終了した案件の更新を止める、または保管して一覧から外す | 未実装候補 | 終了、再開、アーカイブの操作はありません。 |
| [プロジェクトの複製・削除](https://www.redmine.org/projects/redmine/wiki/RedmineProjects) | 類似案件を既存の構成から作成したり、不要な案件を削除したりする | 未実装候補 | 新規作成と名称・説明の編集が可能です。複製や削除はできません。 |
| [モジュール](https://www.redmine.org/projects/redmine/wiki/RedmineProjectSettings) | 案件に必要な機能だけを選び、データを残して無効化する | 未実装候補 | 案件ごとに機能の有効・無効を指定する設定はありません。 |
| [プロジェクト概要](https://www.redmine.org/projects/redmine/wiki/RedmineProjectOverview) | メンバー、種別別件数、最新ニュースを一画面で見る | 一部 | ボードや集計で状態ごとの件数を確認できます。ニュースを含む概要画面はありません。 |
| [ブックマーク（Redmine.JP）](https://redmine.jp/faq/project/bookmark/) | よく使う案件へすぐ移動する | 未実装候補 | サイドバーから案件を切り替えます。お気に入り登録はありません。 |

**Bluemine の権限の単位**は、閲覧、プロジェクト設定の編集、参加者の管理、起票、チケットの編集、コメント、作業時間の記録、画像の添付です。Web と MCP で同じ権限を確認します。MCP の接続可否と書き込みの許可は、さらに [MCP の設定](mcp-tools.md) で制御します。

## チケットの入力規則と分類

| 機能と出典 | Redmine での用途 | 判定 | Bluemine での扱い |
| --- | --- | --- | --- |
| [トラッカー](https://www.redmine.org/projects/redmine/wiki/RedmineIssueTrackingSetup) | 問い合わせや不具合などの種別に応じて項目と初期状態を分ける | 一部 | タスク、バグ、機能の 3 種別を選べます。種別の追加や種別ごとの項目設定はできません。 |
| [ステータス](https://www.redmine.org/projects/redmine/wiki/RedmineIssueTrackingSetup) | 作業段階と完了とみなす状態を定義する | 一部 | 未着手、進行中、レビュー中、完了の 4 状態です。状態を追加する機能はありません。 |
| [ワークフロー](https://www.redmine.org/projects/redmine/wiki/RedmineIssueTrackingSetup) | ロール・種別ごとに状態遷移と必須・読み取り専用項目を制御する | 未実装候補 | チケット編集の許可は設定できます。変更前後の状態の組み合わせや項目ごとの制約は設定できません。 |
| [列挙項目](https://www.redmine.org/projects/redmine/wiki/RedmineEnumerations) | 優先度、作業分類、文書分類などの共通の選択肢を管理する | 一部 | 優先度は低、通常、高、緊急の固定値です。管理者が選択肢を増減する機能はありません。 |
| [チケットのカテゴリ](https://www.redmine.org/projects/redmine/wiki/RedmineProjectSettings) | 案件内の担当領域を分け、分類から担当者を自動設定する | 未実装候補 | 案件固有のカテゴリと自動割り当てはありません。 |
| [カスタムフィールド](https://www.redmine.org/projects/redmine/wiki/RedmineCustomFields) | チケット、利用者、案件、作業記録などに独自の入力欄と検証規則を追加する | 未実装候補 | テンプレートで既存欄の初期値を用意できます。項目自体の追加はできません。 |

## 起票・関連付け・検索

| 機能と出典 | Redmine での用途 | 判定 | Bluemine での扱い |
| --- | --- | --- | --- |
| [チケットの作成・編集](https://www.redmine.org/projects/redmine/wiki/RedmineIssues) | 件名、説明、担当、期日などを記録して対応状況を更新する | 実装済 | 一覧やボードから詳細を開き、更新します。競合した版では上書きを止めます。 |
| [コメントと変更履歴](https://www.redmine.org/projects/redmine/wiki/RedmineIssues) | 対応の経緯や変更者を後から確認する | 実装済 | チケット単位でコメントや変更内容を記録者・日時とともに確認できます。 |
| [コメントの修正・チケット削除](https://www.redmine.org/projects/redmine/wiki/RedmineRoles) | 誤記や誤登録を訂正・削除する | 未実装候補 | 保存後のコメントの編集、チケットや履歴の削除はできません。 |
| [親子チケット](https://www.redmine.org/projects/redmine/wiki/RedmineIssues) | 大きな作業を複数の担当者や工程に分ける | 実装済 | 同じ案件内で子・孫の作成、親の付け替え、親の解除、ツリー表示ができます。 |
| [親の値の集計](https://www.redmine.org/projects/redmine/wiki/RedmineSettings)・[子との関係](https://www.redmine.org/projects/redmine/wiki/RedmineIssues) | 子の予定や実績を親から把握する | 一部 | 子孫の完了件数・合計時間・期間を表示します。親自身の期日や状態は独立しており、子に連動して書き換わりません。 |
| [関連チケット](https://www.redmine.org/projects/redmine/wiki/RedmineIssues) | 重複、依存、先行・後続などを表し、順序や完了を制約する | 未実装候補 | 親子以外のリンク、依存日数、後続チケットの自動再計算には対応していません。 |
| [ウォッチャー](https://www.redmine.org/projects/redmine/wiki/RedmineIssues) | 担当者以外の関係者も特定のチケットの更新を受け取る | 未実装候補 | 個別の購読者登録や更新通知はありません。 |
| [一覧とフィルター](https://www.redmine.org/projects/redmine/wiki/RedmineIssueList) | 担当者や状態を指定して対象を絞り込む | 実装済 | 担当者、種別、優先度、状態、期限超過を組み合わせ、表示形式を切り替えても条件を維持します。 |
| [カスタムクエリ](https://www.redmine.org/projects/redmine/wiki/RedmineIssueList) | 検索条件や表示列に名前を付けて保存・共有する | 未実装候補 | 条件の永続保存や他の利用者との共有、表示列の選択はできません。 |
| [一括編集・複製・移動](https://www.redmine.org/projects/redmine/wiki/RedmineIssueList) | 複数のチケットをまとめて更新したり別案件へ移したりする | 未実装候補 | 編集はチケット単位です。別案件への移動や複製はできません。 |
| [横断検索](https://www.redmine.org/projects/redmine/wiki/RedmineSearch) | 対象案件や情報の種類を選び、必要な記録を探す | 一部 | 開いている案件のチケット番号・件名・説明を検索できます。全案件やコメントをまとめて検索する機能はありません。 |
| [チケット集計](https://www.redmine.org/projects/redmine/wiki/RedmineIssueSummary) | 種別や担当者などの内訳から対象チケットをたどる | 一部 | 絞り込み結果について状態別の件数、割合、期限超過、作業時間を表示します。集計軸の切り替えはできません。 |
| [CSV 取り込み（Redmine.JP）](https://redmine.jp/faq/issue/csv/)・[書き出し](https://www.redmine.org/projects/redmine/wiki/RedmineSettings) | 表データから一括起票し、一覧を CSV や PDF で配布する | 未実装候補 | 一覧のファイル入出力や既存データの自動移行はありません。 |

## リリース計画・日程・工数

| 機能と出典 | Redmine での用途 | 判定 | Bluemine での扱い |
| --- | --- | --- | --- |
| [対象バージョン](https://www.redmine.org/projects/redmine/wiki/RedmineProjectSettings) | チケットをリリース単位に束ね、期日や共有先を管理する | 未実装候補 | Bluemine の `version` は同時編集の競合を検出するための版番号です。リリース先を表す項目はありません。 |
| [ロードマップ](https://www.redmine.org/projects/redmine/wiki/RedmineRoadmap)・[バージョン概要](https://www.redmine.org/projects/redmine/wiki/RedmineVersion) | リリース別に残件、進捗、予定・実績時間を把握する | 未実装候補 | 対象バージョンごとの一覧や達成率の集計はありません。 |
| [ガントチャート](https://www.redmine.org/projects/redmine/wiki/RedmineGantt)・[階層の開閉（Redmine.JP）](https://blog.redmine.jp/articles/4_1/new-features-p1/) | 親子の工程を時間軸で確認する | 実装済 | 1・3・6 か月表示で親子の行を開閉できます。日程の直接編集は [ガントチャートの使い方](gantt.md) を参照してください。 |
| [月間カレンダー](https://www.redmine.org/projects/redmine/wiki/RedmineCalendar) | 開始日、期日、リリース日を月ごとに把握する | 一部 | チケットの開始日と期日を表示します。対象バージョンの期日は未対応です。 |
| [進捗率](https://www.redmine.org/projects/redmine/wiki/RedmineIssueTrackingSetup) | チケットごとに達成度を数値化し、状態変更と連動させる | 未実装候補 | チェックリストや子孫の完了件数を確認できます。独立した進捗率の入力と自動計算はありません。 |
| [作業時間の記録](https://www.redmine.org/projects/redmine/wiki/RedmineTimeTracking) | 作業者がチケット別に実績時間と補足を記録する | 実装済 | チケットの履歴に分単位で追記し、必要に応じてコメントを添えます。 |
| [工数の見積もりと分類](https://www.redmine.org/projects/redmine/wiki/RedmineTimeTracking) | 見積もりを設定し、案件に直接記録した時間や作業区分と比較する | 未実装候補 | 見積もり、チケットを介さない作業記録、作業区分の選択はありません。 |
| [作業時間の明細](https://www.redmine.org/projects/redmine/wiki/RedmineTimelogDetails)・[集計](https://www.redmine.org/projects/redmine/wiki/RedmineTimelogReport) | 期間、作業者、活動などで工数を集計・出力する | 一部 | チケットごとの記録と状態別の合計を確認できます。作業者や期間別の工数表と CSV 出力はありません。 |

## 共同作業・資料・通知

| 機能と出典 | Redmine での用途 | 判定 | Bluemine での扱い |
| --- | --- | --- | --- |
| [プロジェクトの活動](https://www.redmine.org/projects/redmine/wiki/RedmineProjectActivity) | 案件内や複数案件にまたがる変更を時系列で追う | 未実装候補 | 個別チケットの履歴を開いて確認します。案件全体の活動一覧はありません。 |
| [Wiki](https://www.redmine.org/projects/redmine/wiki/RedmineWikis) | 手順書を階層化し、版の比較やページの保護を行う | 未実装候補 | チケットから独立した共同編集ページはありません。 |
| [フォーラム](https://www.redmine.org/projects/redmine/wiki/RedmineForums) | 議題別にトピックを立てて返信する | 未実装候補 | 議論の記録はチケットのコメントで行います。掲示板はありません。 |
| [ニュース](https://www.redmine.org/projects/redmine/wiki/RedmineNews) | 案件のお知らせを要約付きで掲載する | 未実装候補 | 告知用の投稿欄や最新ニュースの一覧はありません。 |
| [文書](https://www.redmine.org/projects/redmine/wiki/RedmineDocuments) | 分類や説明を付けて資料を共有する | 未実装候補 | 文書を分類して保管する機能はありません。 |
| [ファイル](https://www.redmine.org/projects/redmine/wiki/RedmineFiles) | 成果物を登録し、対象バージョン別に配布する | 未実装候補 | プロジェクトの成果物を管理する一覧はありません。 |
| [添付ファイル](https://www.redmine.org/projects/redmine/wiki/RedmineAttachedFiles) | チケットなどに画像や資料を添える | 一部 | 1 件のコメントに PNG または JPEG を 1 枚添付できます。任意形式のファイルや複数枚の同時添付はできません。 |
| [書式設定](https://www.redmine.org/projects/redmine/wiki/RedmineTextFormatting) | 見出し、リンクなどで長い説明を読みやすくする | 未実装候補 | 説明とコメントはプレーンテキストで表示します。Markdown や Textile の書式は解釈しません。 |
| [メンション・リアクション（Redmine.JP）](https://redmine.jp/releases/) | 特定の利用者に呼びかけ、反応を伝える | 未実装候補 | 名前を書いても通知されません。リアクションボタンはありません。 |
| [メール通知](https://www.redmine.org/projects/redmine/wiki/RedmineAccounts)・[期限のリマインダー](https://www.redmine.org/projects/redmine/wiki/RedmineReminderEmails) | 更新の通知先を選び、期日が迫った担当分を知らせる | 未実装候補 | 期限超過は画面で確認できます。メールの送信や定時通知はありません。 |
| [受信メール](https://www.redmine.org/projects/redmine/wiki/RedmineSettings)・[フィード](https://www.redmine.org/projects/redmine/wiki/Features) | メールから起票・返信し、更新を Atom で購読する | 未実装候補 | メールの受け付けとフィード配信はありません。 |

## システム管理・外部連携・拡張

| 機能と出典 | Redmine での用途 | 判定 | Bluemine での扱い |
| --- | --- | --- | --- |
| [システム設定](https://www.redmine.org/projects/redmine/wiki/RedmineSettings) | 表示名、初期設定、ファイルの制限などを管理する | 一部 | 表示名、待受先、保存先、テンプレートなどは [TOML 設定](operations.md) で管理します。すべてを画面から変更する仕組みはありません。 |
| [環境情報](https://www.redmine.org/projects/redmine/wiki/RedmineAdminInformation) | 管理画面で稼働環境や設定の状態を確認する | 未実装候補 | 設定の問題は起動時のエラーで確認します。環境情報や診断結果を一覧にする画面はありません。 |
| [テーマと表示](https://www.redmine.org/projects/redmine/wiki/RedmineSettings)・[多言語](https://www.redmine.org/projects/redmine/wiki/Features) | 表示テーマ、言語、日付の形式を組織に合わせる | 一部 | [システム設定との連動、ライト、ダーク](ui.md)をブラウザーごとに選べます。外部テーマの読み込み、言語や日付書式の切り替えはありません。 |
| [外部連携の個人認証（Redmine.JP）](https://redmine.jp/faq/api/api-key/) | 個人の認証情報を使って外部ツールからアクセスする | 一部 | Bluemine は「個人設定」で MCP 用の個人トークンを発行・失効できます。接続後も操作ごとに本人の有効性と権限を確認します。Redmine の API キーは使えません。 |
| [外部サービスとの連携](https://www.redmine.org/projects/redmine/wiki/RedmineSettings) | REST API を有効にして他のツールから業務データを扱う | 一部 | 連携用には標準入出力の MCP でチケットの照会・作成・編集・追記を提供します。Redmine の REST API や OAuth 2.0 による連携はありません。[Redmine.JP のリリース履歴](https://redmine.jp/releases/)も参照してください。 |
| [リポジトリの閲覧](https://www.redmine.org/projects/redmine/wiki/RedmineRepository)・[統計](https://www.redmine.org/projects/redmine/wiki/RedmineRepositoryStatistics) | 変更履歴、差分や作業者別の変更量を確認する | 未実装候補 | リポジトリとの接続、コミットとチケットの関連付け、変更量の集計はありません。 |
| [複数のデータベース](https://www.redmine.org/projects/redmine/wiki/Features) | 運用環境に応じて保存先のデータベース製品を選ぶ | 意図的対象外 | 外部サーバーの用意が不要な配布形態を優先し、内蔵の SQLite を使用します。Redmine の既存データベースを直接開く機能も対象外です。 |
| [プラグインの導入](https://www.redmine.org/plugins) | 標準にない機能を第三者の拡張で追加する | 意図的対象外 | OS ごとに一つの実行ファイルで配るため、既存の Redmine プラグインを読み込む仕組みは持ちません。必要な機能を選んで組み込みます。 |

ボード、チェックリスト、起票用テンプレート、ガントチャート上でのドラッグ編集など、拡張製品の操作は[プラグインの機能調査](research.md)にまとめています。画像の貼り付けは[本体への追加とプラグインとの重複](redmine-changes.md#画像の貼り付けとプラグインの重複)も確認しました。
