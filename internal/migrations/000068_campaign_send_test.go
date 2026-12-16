package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"slices"
	"testing"
)

func TestGrantCampaignSend(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	col, err := app.FindCollectionByNameOrId("roles")
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct {
		kind  string
		perms []string
		grant bool
	}{
		{"user", []string{"campaigns:manage", "lists:get_all"}, true},
		{"user", []string{"campaigns:manage_all"}, true},
		{"user", []string{"campaigns:get"}, false},
		{"user", []string{"campaigns:manage", "campaigns:send"}, true},
		{"list", []string{"campaigns:manage"}, false},
	} {
		r := core.NewRecord(col)
		r.Set("type", tc.kind)
		r.Set("legacy_id", 500+i)
		r.Set("permissions", tc.perms)
		if err := app.Save(r); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := grantCampaignSend(app); err != nil {
				t.Fatal(err)
			}
		}
		saved, err := app.FindRecordById("roles", r.Id)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		if err := saved.UnmarshalJSONField("permissions", &got); err != nil {
			t.Fatal(err)
		}
		want := tc.perms
		if tc.grant && !slices.Contains(want, "campaigns:send") {
			want = append(want, "campaigns:send")
		}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}
