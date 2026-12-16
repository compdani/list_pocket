package auth

import (
	"slices"
	"testing"
)

func TestScopedListPermissions(t *testing.T) {
	u := User{
		UserRoleID:    SuperAdminRoleID + 1,
		GetListIDs:    []string{"read", "both"},
		ManageListIDs: []string{"both", "write"},
		ListPermissionsMap: map[string]map[string]struct{}{
			"read":  {PermListGet: {}},
			"both":  {PermListGet: {}, PermListManage: {}},
			"write": {PermListManage: {}},
		},
	}
	for mask, want := range map[PermType][]string{
		0: nil, PermTypeGet: {"read", "both"}, PermTypeManage: {"both", "write"},
		PermTypeGet | PermTypeManage: {"read", "both", "write"},
	} {
		all, ids := u.GetPermittedLists(mask)
		if all || !slices.Equal(ids, want) {
			t.Errorf("mask %d: all=%v ids=%v, want %v", mask, all, ids, want)
		}
		got := u.FilterListsByPerm(mask, []string{"read", "unknown", "both", "write"})
		if !slices.Equal(got, want) {
			t.Errorf("filter %d: got %v, want %v", mask, got, want)
		}
	}
}
