package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/core"
)

func flowListCall(t *testing.T, h func(*pbcore.RequestEvent) error, target, id string) any {
	t.Helper()
	re := &pbcore.RequestEvent{}
	re.Request = httptest.NewRequest("GET", target, nil)
	if id != "" {
		re.Request.SetPathValue("id", id)
	}
	rec := httptest.NewRecorder()
	re.Response = rec
	if err := h(re); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Data any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %v %s", target, err, rec.Body.String())
	}
	return out.Data
}

func TestFlowListEndpoints_batchLookups(t *testing.T) {
	a, sub, runs := boardsTestApp(t)
	if _, err := a.moveContactOnBoard(core.BoardCardMove{Board: "pipeline", Subscriber: sub, Stage: "customer", Actor: "Sam"}); err != nil {
		t.Fatal(err)
	}
	if runs() != 1 {
		t.Fatal("expected one run")
	}
	run, err := a.pb.FindFirstRecordByFilter("flow_runs", "id != ''")
	if err != nil {
		t.Fatal(err)
	}
	save := func(collection string, fields map[string]any) *pbcore.Record {
		col, err := a.pb.FindCollectionByNameOrId(collection)
		if err != nil {
			t.Fatal(err)
		}
		r := pbcore.NewRecord(col)
		for k, v := range fields {
			r.Set(k, v)
		}
		if err := a.pb.SaveNoValidate(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	node := save("flow_node_runs", map[string]any{"workflow_run": run.Id, "node_id": "ask"})
	save("flow_agent_runs", map[string]any{"node_run": node.Id})
	latest := save("flow_agent_runs", map[string]any{"node_run": node.Id})
	save("flow_run_steps", map[string]any{"agent_run": latest.Id, "seq": 1})
	save("flow_run_steps", map[string]any{"agent_run": latest.Id, "seq": 2})
	approval := save("flow_approvals", map[string]any{"node_run": node.Id, "status": "pending", "title": "ok?"})
	save("flow_approvals", map[string]any{"node_run": "missing", "status": "pending", "title": "orphan"})

	flows := flowListCall(t, a.GetFlows, "/", "").([]any)
	if len(flows) != 1 {
		t.Fatalf("flows: %v", flows)
	}
	f := flows[0].(map[string]any)
	if _, ok := f["draft"]; ok {
		t.Fatal("draft leaked into the list")
	}
	if f["pending_approvals"].(float64) != 2-1 || f["last_run"].(map[string]any)["id"] != run.Id {
		t.Fatalf("summary: %v", f)
	}

	list := flowListCall(t, a.GetFlowRuns, "/?limit=10", "").([]any)
	if len(list) != 1 || list[0].(map[string]any)["workflow_name"] != "on_customer" {
		t.Fatalf("runs: %v", list)
	}
	if _, ok := list[0].(map[string]any)["test_definition"]; ok {
		t.Fatal("test_definition leaked into the run list")
	}

	detail := flowListCall(t, a.GetFlowRun, "/", run.Id).(map[string]any)
	nodes := detail["nodes"].([]any)
	steps := nodes[0].(map[string]any)["agent_steps"].([]any)
	if len(steps) != 2 || steps[0].(map[string]any)["agent_run"] != latest.Id {
		t.Fatalf("agent steps: %v", steps)
	}

	approvals := flowListCall(t, a.GetFlowApprovals, "/", "").([]any)
	if len(approvals) != 2 {
		t.Fatalf("approvals: %v", approvals)
	}
	for _, raw := range approvals {
		row := raw.(map[string]any)
		if row["id"] == approval.Id {
			if row["run_id"] != run.Id || row["node_id"] != "ask" || row["workflow_name"] != "on_customer" {
				t.Fatalf("approval context: %v", row)
			}
		} else if _, ok := row["run_id"]; ok {
			t.Fatalf("orphan approval got context: %v", row)
		}
	}
}
