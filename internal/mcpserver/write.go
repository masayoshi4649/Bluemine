package mcpserver

import (
	"context"
	"errors"
	"strings"

	"github.com/masayoshi4649/Bluemine/internal/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// issueFields は省略と明示的な空欄を区別するため、任意項目をポインターで受け取ります。
type issueFields struct {
	ParentID        *int64        `json:"parentId,omitempty" jsonschema:"同じプロジェクトの親チケット番号。0 で親を解除"`
	Description     *string       `json:"description,omitempty" jsonschema:"説明。空文字列で消去"`
	Kind            *string       `json:"kind,omitempty" jsonschema:"種別。task、bug、feature のいずれか。新規の既定は task"`
	Status          *string       `json:"status,omitempty" jsonschema:"状態。todo、doing、review、done のいずれか。新規の既定は todo"`
	Priority        *string       `json:"priority,omitempty" jsonschema:"優先度。low、normal、high、urgent のいずれか。新規の既定は normal"`
	Assignee        *string       `json:"assignee,omitempty" jsonschema:"個人の担当者。list_projects の members にある表示名を指定。グループと併用不可、空文字列で担当を解除"`
	AssigneeUserID  *int64        `json:"assigneeUserId,omitempty" jsonschema:"個人の確認用の利用者番号。assignee と一緒に list_projects の memberIds から指定"`
	AssigneeGroupID *int64        `json:"assigneeGroupId,omitempty" jsonschema:"担当グループ。list_projects の assignableGroups にある id を指定。個人と併用不可、0 で担当を解除"`
	Start           *string       `json:"start,omitempty" jsonschema:"開始日。YYYY-MM-DD 形式、空文字列で解除"`
	Due             *string       `json:"due,omitempty" jsonschema:"期日。YYYY-MM-DD 形式、空文字列で解除"`
	Checks          []store.Check `json:"checks,omitempty" jsonschema:"チェックリスト全体。各項目に text と done を指定し、空配列で全件を解除"`
}

type createInput struct {
	ProjectID int64  `json:"projectId" jsonschema:"新規チケットの所属プロジェクト番号"`
	Title     string `json:"title" jsonschema:"チケットの件名"`
	issueFields
}

type updateInput struct {
	IssueID int64   `json:"issueId" jsonschema:"更新するチケットの番号"`
	Version int64   `json:"version" jsonschema:"取得時点のチケットの版。競合検出に使用"`
	Title   *string `json:"title,omitempty" jsonschema:"新しい件名"`
	issueFields
}

type commentInput struct {
	IssueID int64  `json:"issueId" jsonschema:"追記するチケットの番号"`
	Body    string `json:"body,omitempty" jsonschema:"コメント本文。作業時間だけを記録する場合は省略可能"`
	Minutes int    `json:"minutes,omitempty" jsonschema:"作業時間を分単位で指定。0〜1440、既定は 0"`
}

// ----------------------------------------

// apply は入力で指定された項目だけを反映します。
//
// # 引数
//
//   - i（*store.Issue） 初期値または更新前のチケット
//
// # 返り値
//
//   - error 個人とグループの同時指定など担当の入力エラー
func (f issueFields) apply(i *store.Issue) error {
	if f.Assignee != nil || f.AssigneeGroupID != nil || f.AssigneeUserID != nil {
		i.AssigneeUserID = 0
		i.Assignee, i.AssigneeGroupID, i.AssigneeGroupName = "", 0, ""
		if f.Assignee != nil {
			i.Assignee = strings.TrimSpace(*f.Assignee)
		}
		if f.AssigneeUserID != nil {
			if i.Assignee == "" || *f.AssigneeUserID < 1 {
				return errors.New("担当の利用者番号は表示名と一緒に 1 以上で指定してください")
			}
			i.AssigneeUserID = *f.AssigneeUserID
		}
		if f.AssigneeGroupID != nil {
			i.AssigneeGroupID = *f.AssigneeGroupID
		}
		if i.AssigneeGroupID < 0 {
			return errors.New("担当グループの番号は 0 以上で指定してください")
		}
		if i.Assignee != "" && i.AssigneeGroupID != 0 {
			return errors.New("担当者と担当グループは同時に指定できません")
		}
	}

	// ----------------------------------------

	if f.ParentID != nil {
		i.ParentID = *f.ParentID
	}
	if f.Description != nil {
		i.Description = *f.Description
	}
	if f.Kind != nil {
		i.Kind = *f.Kind
	}
	if f.Status != nil {
		i.Status = *f.Status
	}
	if f.Priority != nil {
		i.Priority = *f.Priority
	}
	if f.Start != nil {
		i.Start = *f.Start
	}
	if f.Due != nil {
		i.Due = *f.Due
	}
	if f.Checks != nil {
		i.Checks = f.Checks
	}
	return nil
}

// ----------------------------------------

// createIssue はプロジェクトにチケットを追加します。
//
// # 引数
//
//   - ctx（context.Context） 処理の期限と中断の制御
//   - req（*mcp.CallToolRequest） MCP の呼び出し情報
//   - in（createInput） プロジェクト番号と起票内容
//
// # 返り値
//
//   - *mcp.CallToolResult SDK が組み立てるため nil
//   - store.Issue 登録したチケット
//   - error 入力や保存時のエラー
func (b *tools) createIssue(ctx context.Context, req *mcp.CallToolRequest, in createInput) (*mcp.CallToolResult, store.Issue, error) {
	i := store.Issue{ProjectID: in.ProjectID, Title: in.Title, Kind: "task", Status: "todo", Priority: "normal"}
	if err := in.apply(&i); err != nil {
		return nil, store.Issue{}, err
	}
	saved, err := b.db.SaveIssue(ctx, i, b.actor)
	return nil, saved, toolError(err)
}

// updateIssue は取得時の版を確認し、指定項目を反映して保存します。
//
// # 引数
//
//   - ctx（context.Context） 処理の期限と中断の制御
//   - req（*mcp.CallToolRequest） MCP の呼び出し情報
//   - in（updateInput） チケット番号、取得時の版、変更内容
//
// # 返り値
//
//   - *mcp.CallToolResult SDK が組み立てるため nil
//   - store.Issue 更新したチケット
//   - error 入力、競合、保存時のエラー
func (b *tools) updateIssue(ctx context.Context, req *mcp.CallToolRequest, in updateInput) (*mcp.CallToolResult, store.Issue, error) {
	i, err := b.db.Issue(ctx, in.IssueID)
	if err != nil {
		return nil, store.Issue{}, toolError(err)
	}
	if in.Version != i.Version {
		return nil, store.Issue{}, store.ErrConflict
	}
	if in.Title != nil {
		i.Title = *in.Title
	}
	if err := in.apply(&i); err != nil {
		return nil, store.Issue{}, err
	}
	saved, err := b.db.SaveIssue(ctx, i, b.actor)
	return nil, saved, toolError(err)
}

// addComment はコメントと作業時間を個人トークンの利用者名で追記します。
//
// # 引数
//
//   - ctx（context.Context） 処理の期限と中断の制御
//   - req（*mcp.CallToolRequest） MCP の呼び出し情報
//   - in（commentInput） チケット番号、コメント、作業時間
//
// # 返り値
//
//   - *mcp.CallToolResult SDK が組み立てるため nil
//   - store.Event 追記した履歴
//   - error 入力や保存時のエラー
func (b *tools) addComment(ctx context.Context, req *mcp.CallToolRequest, in commentInput) (*mcp.CallToolResult, store.Event, error) {
	event, err := b.db.AddEvent(ctx, in.IssueID, b.actor, in.Body, in.Minutes)
	return nil, event, toolError(err)
}
