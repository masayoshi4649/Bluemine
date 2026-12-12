package mcpserver

import (
	"context"
	"errors"
	"strings"

	"github.com/masayoshi4649/Bluemine/internal/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type projectList struct {
	Projects []store.Project `json:"projects"`
}

type searchInput struct {
	ProjectID       int64  `json:"projectId" jsonschema:"対象のプロジェクト番号"`
	ParentID        *int64 `json:"parentId,omitempty" jsonschema:"親の番号。0 で親なし、省略で全階層"`
	AssigneeGroupID *int64 `json:"assigneeGroupId,omitempty" jsonschema:"担当グループの番号。0 で個人担当または担当なし、省略ですべて"`
	Keyword         string `json:"keyword,omitempty" jsonschema:"件名と説明に対する部分一致。大文字と小文字の区別なし"`
	Status          string `json:"status,omitempty" jsonschema:"状態。todo、doing、review、done のいずれか"`
	Offset          int    `json:"offset,omitempty" jsonschema:"検索後に先頭から飛ばす件数。既定は 0"`
	Limit           *int   `json:"limit,omitempty" jsonschema:"取得件数。1〜100、既定は 20"`
}

type summary struct {
	ID                int64  `json:"id"`
	ParentID          int64  `json:"parentId"`
	Title             string `json:"title"`
	Kind              string `json:"kind"`
	Status            string `json:"status"`
	Priority          string `json:"priority"`
	Assignee          string `json:"assignee"`
	AssigneeUserID    int64  `json:"assigneeUserId"`
	AssigneeGroupID   int64  `json:"assigneeGroupId"`
	AssigneeGroupName string `json:"assigneeGroupName"`
	Start             string `json:"start"`
	Due               string `json:"due"`
	Minutes           int    `json:"minutes"`
	Version           int64  `json:"version"`
}

type issueList struct {
	Total  int       `json:"total"`
	Offset int       `json:"offset"`
	Issues []summary `json:"issues"`
}

type detailInput struct {
	IssueID int64 `json:"issueId" jsonschema:"取得するチケットの番号"`
}

type detail struct {
	Issue    store.Issue   `json:"issue"`
	Events   []store.Event `json:"events"`
	Children []summary     `json:"children"`
}

// ----------------------------------------

// listProjects はプロジェクトの一覧を取得します。
//
// # 引数
//
//   - ctx（context.Context） 処理の期限と中断の制御
//   - req（*mcp.CallToolRequest） MCP の呼び出し情報
//   - in（struct{}） 空の入力
//
// # 返り値
//
//   - *mcp.CallToolResult SDK が組み立てるため nil
//   - projectList プロジェクト一覧
//   - error 読み取り時のエラー
func (b *tools) listProjects(ctx context.Context, req *mcp.CallToolRequest, in struct{}) (*mcp.CallToolResult, projectList, error) {
	projects, err := b.db.Projects(ctx)
	return nil, projectList{Projects: projects}, toolError(err)
}

// summarize は一覧向けに説明とチェック項目を除いたチケットの概要を作ります。
//
// # 引数
//
//   - i（store.Issue） 元のチケット
//
// # 返り値
//
//   - summary 検索結果と子チケット一覧に使う情報
func summarize(i store.Issue) summary {
	return summary{
		ID: i.ID, ParentID: i.ParentID, Title: i.Title, Kind: i.Kind, Status: i.Status, Priority: i.Priority,
		Assignee: i.Assignee, AssigneeUserID: i.AssigneeUserID, AssigneeGroupID: i.AssigneeGroupID, AssigneeGroupName: i.AssigneeGroupName,
		Start: i.Start, Due: i.Due, Minutes: i.Minutes, Version: i.Version,
	}
}

// listIssues はチケットを絞り込んだ後に指定範囲を切り出します。
//
// # 引数
//
//   - ctx（context.Context） 処理の期限と中断の制御
//   - req（*mcp.CallToolRequest） MCP の呼び出し情報
//   - in（searchInput） プロジェクト番号、検索条件、取得範囲
//
// # 返り値
//
//   - *mcp.CallToolResult SDK が組み立てるため nil
//   - issueList 一致した総件数、開始位置、チケットの一覧
//   - error 入力や読み取り時のエラー
func (b *tools) listIssues(ctx context.Context, req *mcp.CallToolRequest, in searchInput) (*mcp.CallToolResult, issueList, error) {
	limit := 20
	if in.Limit != nil {
		limit = *in.Limit
	}
	if in.Offset < 0 || limit < 1 || limit > 100 {
		return nil, issueList{}, errors.New("offset は 0 以上、limit は 1〜100 で指定してください")
	}
	if in.ParentID != nil && *in.ParentID < 0 {
		return nil, issueList{}, errors.New("親チケット番号は 0 以上で指定してください")
	}
	if in.AssigneeGroupID != nil && *in.AssigneeGroupID < 0 {
		return nil, issueList{}, errors.New("担当グループの番号は 0 以上で指定してください")
	}
	switch in.Status {
	case "", "todo", "doing", "review", "done":
	default:
		return nil, issueList{}, errors.New("状態は todo、doing、review、done のいずれかを指定してください")
	}

	// ----------------------------------------

	issues, err := b.db.Issues(ctx, in.ProjectID)
	if err != nil {
		return nil, issueList{}, toolError(err)
	}
	keyword := strings.ToLower(strings.TrimSpace(in.Keyword))
	result := issueList{Offset: in.Offset, Issues: []summary{}}
	for _, i := range issues {
		if in.ParentID != nil && *in.ParentID != i.ParentID || in.Status != "" && in.Status != i.Status {
			continue
		}
		if in.AssigneeGroupID != nil && *in.AssigneeGroupID != i.AssigneeGroupID {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(i.Title), keyword) && !strings.Contains(strings.ToLower(i.Description), keyword) {
			continue
		}
		if result.Total >= in.Offset && len(result.Issues) < limit {
			result.Issues = append(result.Issues, summarize(i))
		}
		result.Total++
	}
	return nil, result, nil
}

// getIssue はチケットの現在値、履歴、直下の子チケットをまとめて返します。
//
// # 引数
//
//   - ctx（context.Context） 処理の期限と中断の制御
//   - req（*mcp.CallToolRequest） MCP の呼び出し情報
//   - in（detailInput） 取得するチケット番号
//
// # 返り値
//
//   - *mcp.CallToolResult SDK が組み立てるため nil
//   - detail チケットの詳細
//   - error 読み取り時のエラー
func (b *tools) getIssue(ctx context.Context, req *mcp.CallToolRequest, in detailInput) (*mcp.CallToolResult, detail, error) {
	issue, err := b.db.Issue(ctx, in.IssueID)
	if err != nil {
		return nil, detail{}, toolError(err)
	}
	events, err := b.db.Events(ctx, issue.ID)
	if err != nil {
		return nil, detail{}, toolError(err)
	}
	issues, err := b.db.Issues(ctx, issue.ProjectID)
	if err != nil {
		return nil, detail{}, toolError(err)
	}
	children := []summary{}
	for _, i := range issues {
		if i.ParentID == issue.ID {
			children = append(children, summarize(i))
		}
	}
	return nil, detail{Issue: issue, Events: events, Children: children}, nil
}
