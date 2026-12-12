// Package store はプロジェクトとチケットを SQLite に保存します。
package store

import (
	"errors"
	"time"
)

var (
	ErrInvalid  = errors.New("入力内容を確認してください")
	ErrNotFound = errors.New("対象が見つかりません")
	ErrConflict = errors.New("データが変更されたか、同名のプロジェクトがあります")
)

// ----------------------------------------

// Project はチケットをまとめる単位です。
type Project struct {
	ID                     int64            `json:"id"`
	Name                   string           `json:"name"`
	Description            string           `json:"description"`
	Version                int64            `json:"version"`
	Permissions            []string         `json:"permissions"`
	Members                []string         `json:"members"`
	MemberIDs              map[string]int64 `json:"memberIds"`
	GroupAssignment        *bool            `json:"groupAssignment"`
	GroupAssignmentEnabled bool             `json:"groupAssignmentEnabled"`
	AssignableGroups       []GroupOption    `json:"assignableGroups"`
	MyGroupIDs             []int64          `json:"myGroupIds"`
}

// GroupOption は参加や担当の選択に使うグループの番号と表示名です。
type GroupOption struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Role はプロジェクトで付与できる権限をまとめた共通の役割です。
type Role struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	Version     int64    `json:"version"`
	Assignable  bool     `json:"assignable"`
}

// Membership は１人の参加者に付与された複数の役割を表します。
type Membership struct {
	UserID  int64   `json:"userId"`
	RoleIDs []int64 `json:"roleIds"`
}

// Check はチケットに含まれる確認項目です。
type Check struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Issue はチケットの現在の状態です。日付には年月日を、未指定には空文字列を使います。
type Issue struct {
	ID                int64     `json:"id"`
	ProjectID         int64     `json:"projectId"`
	ParentID          int64     `json:"parentId"`
	Title             string    `json:"title"`
	Description       string    `json:"description"`
	Kind              string    `json:"kind"`     // task, bug, feature
	Status            string    `json:"status"`   // todo, doing, review, done
	Priority          string    `json:"priority"` // low, normal, high, urgent
	Assignee          string    `json:"assignee"`
	AssigneeUserID    int64     `json:"assigneeUserId"`
	AssigneeGroupID   int64     `json:"assigneeGroupId"`
	AssigneeGroupName string    `json:"assigneeGroupName"`
	Start             string    `json:"start"`
	Due               string    `json:"due"`
	Checks            []Check   `json:"checks"`
	Version           int64     `json:"version"`
	Minutes           int       `json:"minutes"` // 作業記録からの集計値
	UpdatedAt         time.Time `json:"updatedAt"`
}

// MaxImageSize はコメントに添付する画像の最大バイト数です。
const MaxImageSize = 4 << 20

// Event は作成・更新の履歴、またはコメントと作業時間の記録です。
// 画像は形式だけを記載し、本体は Image で取得します。
type Event struct {
	ID        int64     `json:"id"`
	IssueID   int64     `json:"issueId"`
	Actor     string    `json:"actor"`
	Kind      string    `json:"kind"` // create, update, comment
	Body      string    `json:"body"`
	Minutes   int       `json:"minutes"`
	ImageType string    `json:"imageType,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}
