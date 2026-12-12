package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	_ "modernc.org/sqlite"
)

// Store は単一の SQLite ファイルに対する接続を管理します。
type Store struct {
	db                     *sql.DB
	groupAssignmentDefault atomic.Bool
}

// SetGroupAssignmentDefault は個別の指定がないプロジェクトでのグループ割当の既定値を設定します。
//
// # 引数
//
//   - enabled（bool） 既定でグループへの割り当てを有効にする場合は真
//
// # 返り値
//
//   - なし
func (s *Store) SetGroupAssignmentDefault(enabled bool) {
	s.groupAssignmentDefault.Store(enabled)
}

// ----------------------------------------

// Open は保存先の親ディレクトリを用意し、初回にテーブルを作成します。
//
// # 引数
//
//   - path（string） データベースファイルのパス。:memory: はメモリ上の一時保存を指定
//
// # 返り値
//
//   - *Store 利用可能な保存先。初期化に失敗した場合は nil
//   - error 初期化エラー
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("%w。保存先が空です", ErrInvalid)
	}
	if path != ":memory:" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
			return nil, err
		}
		// Windows のドライブ名の前にもスラッシュを付け、記号をファイル名として扱います。
		path = filepath.ToSlash(absolute)
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		path = (&url.URL{Scheme: "file", Path: path}).String()
	}

	// ----------------------------------------

	// 接続の再作成時にも外部キー制約を適用し、更新前の版の読み取りから排他します。
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := initialize(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("データベースの初期化に失敗しました。%w", err)
	}
	return &Store{db: db}, nil
}

// Close は保存先の接続を閉じます。
//
// # 引数
//
//   - なし
//
// # 返り値
//
//   - error 接続終了時のエラー
func (s *Store) Close() error {
	return s.db.Close()
}

// ----------------------------------------

// initialize はスキーマの版を確認し、初期作成と必要な移行を一括して確定します。
//
// # 引数
//
//   - db（*sql.DB） 初期化対象の接続
//
// # 返り値
//
//   - error 未対応の版または初期化のエラー
func initialize(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	migrations := []string{schemaV1, schemaV2, schemaV3, schemaV4, schemaV5, schemaV6, schemaV7}
	if version < 0 || version > len(migrations) {
		return fmt.Errorf("未対応のデータベースの版です（%d）", version)
	}
	for _, migration := range migrations[version:] {
		if _, err := tx.Exec(migration); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const schemaV1 = `
CREATE TABLE projects (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL COLLATE NOCASE UNIQUE,
	description TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE issues (
	id INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL REFERENCES projects(id),
	title TEXT NOT NULL,
	description TEXT NOT NULL,
	kind TEXT NOT NULL,
	status TEXT NOT NULL,
	priority TEXT NOT NULL,
	assignee TEXT NOT NULL,
	start_date TEXT NOT NULL,
	due_date TEXT NOT NULL,
	checks TEXT NOT NULL CHECK(json_valid(checks)),
	version INTEGER NOT NULL DEFAULT 1,
	updated_ms INTEGER NOT NULL
);
CREATE INDEX issues_project ON issues(project_id);

CREATE TABLE events (
	id INTEGER PRIMARY KEY,
	issue_id INTEGER NOT NULL REFERENCES issues(id),
	actor TEXT NOT NULL,
	kind TEXT NOT NULL,
	body TEXT NOT NULL,
	minutes INTEGER NOT NULL CHECK(minutes BETWEEN 0 AND 1440),
	created_ms INTEGER NOT NULL
);
CREATE INDEX events_issue ON events(issue_id);

PRAGMA user_version = 1;
`

const schemaV2 = `
CREATE TABLE event_images (
	event_id INTEGER PRIMARY KEY REFERENCES events(id),
	image_type TEXT NOT NULL CHECK(image_type IN ('image/png', 'image/jpeg')),
	data BLOB NOT NULL CHECK(length(data) BETWEEN 1 AND 4194304)
);

PRAGMA user_version = 2;
`

const schemaV3 = `
ALTER TABLE issues ADD COLUMN parent_id INTEGER REFERENCES issues(id) CHECK(parent_id <> id);
CREATE INDEX issues_parent ON issues(parent_id);

PRAGMA user_version = 3;
`

const schemaV6 = `
ALTER TABLE projects ADD COLUMN group_assignment INTEGER CHECK(group_assignment IN (0, 1));
ALTER TABLE issues ADD COLUMN assignee_group_id INTEGER REFERENCES user_groups(id);
ALTER TABLE user_groups ADD COLUMN assignable INTEGER NOT NULL DEFAULT 1 CHECK(assignable IN (0, 1));
ALTER TABLE roles ADD COLUMN assignable INTEGER NOT NULL DEFAULT 1 CHECK(assignable IN (0, 1));
UPDATE roles SET assignable = 0 WHERE id = 4;
PRAGMA user_version = 6;
`

// ユーザー登録前の自由入力名は本人か判定できないため、表示名のまま保持します。
const schemaV7 = `
ALTER TABLE issues ADD COLUMN assignee_user_id INTEGER REFERENCES accounts(id);
UPDATE issues SET assignee_user_id = (
  SELECT a.id FROM accounts a JOIN effective_memberships m ON a.id = m.user_id
  WHERE m.project_id = issues.project_id AND a.name = issues.assignee
) WHERE assignee <> '' AND assignee_group_id IS NULL;
CREATE INDEX issues_assignee_user ON issues(assignee_user_id);
PRAGMA user_version = 7;
`

// ----------------------------------------

// rowReader は接続とトランザクションで共通に使う１行の問い合わせです。
type rowReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// readVersion は指定したデータが存在することを確認し、現在の版を返します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - db（rowReader） 接続またはトランザクション
//   - query（string） 版を取得する固定の SQL
//   - id（int64） 対象の番号
//
// # 返り値
//
//   - int64 現在の版
//   - error 未検出または読み取りエラー
func readVersion(ctx context.Context, db rowReader, query string, id int64) (int64, error) {
	var version int64
	err := db.QueryRowContext(ctx, query, id).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return version, err
}

const projectVersion = "SELECT version FROM projects WHERE id = ?"

// ----------------------------------------

// Projects は閲覧できるプロジェクトと実効権限、担当者候補を作成順に取得します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//
// # 返り値
//
//   - []Project プロジェクト一覧
//   - error 利用者の失効または読み取りエラー
func (s *Store) Projects(ctx context.Context) ([]Project, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	a, err := currentAccount(ctx, tx)
	if err != nil {
		return nil, err
	}
	return s.visibleProjects(ctx, tx, a, 0)
}

// SaveProject は新規プロジェクトを登録し、既存の場合は版が一致したときに更新します。
//
// # 引数
//
//   - ctx（context.Context） 操作の期限と中断の制御
//   - p（Project） 保存対象のプロジェクト。ID が 0 の場合は新規作成
//
// # 返り値
//
//   - Project 保存後のプロジェクト
//   - error 権限不足、入力、競合または保存のエラー
func (s *Store) SaveProject(ctx context.Context, p Project) (Project, error) {
	p.Name = strings.TrimSpace(p.Name)
	if err := validateText("プロジェクト名", p.Name, true, 80); err != nil {
		return Project{}, err
	}
	if err := validateText("説明", p.Description, false, 10000); err != nil {
		return Project{}, err
	}

	// ----------------------------------------

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, err
	}
	defer tx.Rollback()
	var account Account
	create := p.ID == 0
	if create {
		account, err = currentAccount(ctx, tx)
		if err != nil {
			return Project{}, err
		}
		if !account.Admin && !account.CanCreate {
			return Project{}, ErrForbidden
		}
	} else {
		access, err := projectAccess(ctx, tx, p.ID, "project")
		if err != nil {
			return Project{}, err
		}
		account = access.account
		if access.version != p.Version {
			return Project{}, ErrConflict
		}
	}
	var duplicate bool
	err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM projects WHERE name = ? AND id <> ?)", p.Name, p.ID).Scan(&duplicate)
	if err != nil {
		return Project{}, err
	}
	if duplicate {
		return Project{}, ErrConflict
	}

	// ----------------------------------------

	if create {
		err = tx.QueryRowContext(ctx, "INSERT INTO projects(name, description, group_assignment) VALUES (?, ?, ?) RETURNING id, version",
			p.Name, p.Description, p.GroupAssignment).Scan(&p.ID, &p.Version)
	} else {
		err = tx.QueryRowContext(ctx, "UPDATE projects SET name = ?, description = ?, group_assignment = ?, version = version + 1 WHERE id = ? RETURNING version",
			p.Name, p.Description, p.GroupAssignment, p.ID).Scan(&p.Version)
	}
	if err != nil {
		return Project{}, err
	}
	if create && account.ID != 0 {
		if _, err := tx.ExecContext(ctx, "INSERT INTO memberships(project_id, user_id, role_id) VALUES (?, ?, 1)", p.ID, account.ID); err != nil {
			return Project{}, err
		}
	}
	projects, err := s.visibleProjects(ctx, tx, account, p.ID)
	if err != nil {
		return Project{}, err
	}
	if len(projects) != 1 {
		return Project{}, ErrForbidden
	}
	return projects[0], tx.Commit()
}
