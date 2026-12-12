package web

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/masayoshi4649/Bluemine/internal/config"
	"github.com/masayoshi4649/Bluemine/internal/store"
)

// TestMemberDirectory は参加者の管理権限だけでは他案件のグループや構成員が分からないことを確認します。
//
// # 引数
//   - t（*testing.T）テストの実行と結果の報告
//
// # 返り値
//   - なし
func TestMemberDirectory(t *testing.T) {
	admin := newTestClient(t, config.Config{})
	member, user := registerMember(admin)
	var p store.Project
	var role store.Role
	var group store.Group
	admin.api("POST", "/api/projects", `{"name":"参加者の設定"}`, 200, &p)
	admin.api("POST", "/api/roles", `{"name":"窓口","permissions":["view","members"]}`, 200, &role)
	admin.api("POST", "/api/groups", `{"name":"別の案件のチーム"}`, 200, nil)
	admin.api("POST", "/api/groups", fmt.Sprintf(`{"name":"開発班","userIds":[%d]}`, user.ID), 200, &group)
	prefix := fmt.Sprintf("/api/projects/%d", p.ID)
	direct := fmt.Sprintf("%s/members/%d", prefix, user.ID)
	admin.api("PUT", direct, fmt.Sprintf(`{"previousRoleIds":[],"roleIds":[%d]}`, role.ID), 204, nil)
	admin.api("PUT", fmt.Sprintf("%s/groups/%d", prefix, group.ID), `{"previousRoleIds":[],"roleIds":[4]}`, 204, nil)

	// ----------------------------------------

	var choices struct {
		Groups        []store.GroupOption
		LockedUserIDs []int64
		ManageGroups  bool
	}
	listed := member.api("GET", prefix+"/members", "", 200, &choices)
	if choices.ManageGroups || len(choices.Groups) != 1 || choices.Groups[0].ID != group.ID ||
		strings.Contains(listed.Body.String(), "別の案件のチーム") || strings.Contains(listed.Body.String(), `"userIds"`) {
		t.Fatal("グループの開示範囲が参加者管理に必要な範囲を超えています")
	}
	if !slices.Contains(choices.LockedUserIDs, user.ID) || !slices.Contains(choices.LockedUserIDs, 1) {
		t.Fatal("本人または上位の管理者が編集できる状態です")
	}

	// ----------------------------------------

	admin.api("PUT", direct, fmt.Sprintf(`{"previousRoleIds":[%d],"roleIds":[1]}`, role.ID), 204, nil)
	listed = member.api("GET", prefix+"/members", "", 200, &choices)
	if !choices.ManageGroups || len(choices.Groups) != 2 || strings.Contains(listed.Body.String(), `"userIds"`) ||
		!slices.Equal(choices.LockedUserIDs, []int64{user.ID}) {
		t.Fatal("プロジェクト管理者に許可されるグループと操作範囲が不正です")
	}
	member.api("GET", "/api/groups", "", 403, nil)
}
