package ticktick

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMoveTaskUsesTaskProjectAndKeepsTheID(t *testing.T) {
	const fromID = "0123456789abcdef01234567"
	const toID = "abcdef0123456789abcdef01"
	const taskID = "fedcba9876543210fedcba98"
	var moved []map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/batch/taskProject":
			if err := json.NewDecoder(r.Body).Decode(&moved); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"id2etag":{},"id2error":{}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/project/"+fromID+"/tasks":
			if len(moved) > 0 {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = w.Write([]byte(`[{"id":"` + taskID + `","projectId":"` + fromID + `","title":"Move me","status":0}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/project/"+toID+"/tasks":
			if len(moved) == 0 {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = w.Write([]byte(`[{"id":"` + taskID + `","projectId":"` + toID + `","title":"Move me","status":0}]`))
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[]`))
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer server.Close()
	client := repositoryTestClient(server)

	res, err := client.MoveTask(taskID, fromID, toID)
	if err != nil {
		t.Fatal(err)
	}
	if res.NewTaskID != taskID || res.PreviousID != taskID {
		t.Fatalf("result=%+v", res)
	}
	if len(moved) != 1 || moved[0]["taskId"] != taskID || moved[0]["fromProjectId"] != fromID || moved[0]["toProjectId"] != toID {
		t.Fatalf("move=%+v", moved)
	}
}

func TestMoveTasksPostsOneBatch(t *testing.T) {
	const fromID = "0123456789abcdef01234567"
	const toID = "abcdef0123456789abcdef01"
	const first = "111111111111111111111111"
	const second = "222222222222222222222222"
	posts := 0
	var moved []map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/batch/taskProject":
			posts++
			if err := json.NewDecoder(r.Body).Decode(&moved); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"id2etag":{},"id2error":{}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/project/"+fromID+"/tasks":
			if posts > 0 {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = w.Write([]byte(`[
				{"id":"` + first + `","projectId":"` + fromID + `","status":0},
				{"id":"` + second + `","projectId":"` + fromID + `","status":0}
			]`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/project/"+toID+"/tasks":
			if posts == 0 {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = w.Write([]byte(`[
				{"id":"` + first + `","projectId":"` + toID + `","status":0},
				{"id":"` + second + `","projectId":"` + toID + `","status":0}
			]`))
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[]`))
		default:
			http.Error(w, "unexpected "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer server.Close()
	client := repositoryTestClient(server)
	n, err := client.MoveTasks([]string{first, second}, fromID, toID)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || posts != 1 || len(moved) != 2 {
		t.Fatalf("n=%d posts=%d moved=%v", n, posts, moved)
	}
}

func TestMoveTasksKeepsAWontDoTaskThatTheListFeedOmits(t *testing.T) {
	const fromID = "inboxfixture"
	const toID = "0123456789abcdef01234567"
	const taskID = "111111111111111111111111"
	moved := false
	var restoredStatus float64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/task/"+taskID && r.URL.RawQuery == "":
			_, _ = w.Write([]byte(`{"id":"` + taskID + `","projectId":"` + fromID + `","title":"Purchase","status":-1}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/batch/task":
			var payload struct {
				Update []map[string]any `json:"update"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if len(payload.Update) == 1 {
				if status, ok := payload.Update[0]["status"].(float64); ok {
					restoredStatus = status
				}
			}
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/batch/taskProject":
			moved = true
			_, _ = w.Write([]byte(`{"id2etag":{},"id2error":{}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/project/"+fromID+"/tasks":
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/project/"+toID+"/tasks":
			if !moved {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = w.Write([]byte(`[{"id":"` + taskID + `","projectId":"` + toID + `","title":"Purchase","status":0}]`))
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer server.Close()
	client := repositoryTestClient(server)
	n, err := client.MoveTasks([]string{taskID}, fromID, toID)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || !moved || restoredStatus != -1 {
		t.Fatalf("n=%d moved=%v status=%v", n, moved, restoredStatus)
	}
}

func TestMoveTaskRejectsASilentNoOp(t *testing.T) {
	const fromID = "0123456789abcdef01234567"
	const toID = "abcdef0123456789abcdef01"
	const taskID = "fedcba9876543210fedcba98"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/batch/taskProject":
			_, _ = w.Write([]byte(`{"id2etag":{},"id2error":{}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/project/"+fromID+"/tasks":
			_, _ = w.Write([]byte(`[{"id":"` + taskID + `","projectId":"` + fromID + `","status":0}]`))
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[]`))
		default:
			http.Error(w, "unexpected "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer server.Close()
	client := repositoryTestClient(server)
	_, err := client.MoveTask(taskID, fromID, toID)
	if err == nil || !strings.Contains(err.Error(), taskID) {
		t.Fatal(err)
	}
}

func TestMoveTasksKeepsTheCompletedTimeOfAnOldDoneTask(t *testing.T) {
	const fromID = "0123456789abcdef01234567"
	const toID = "abcdef0123456789abcdef01"
	const taskID = "111111111111111111111111"
	const doneAt = "2026-10-07T15:53:50.090+0000"
	moved := false
	var patches []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/task/"+taskID && r.URL.RawQuery == "":
			_, _ = w.Write([]byte(`{"id":"` + taskID + `","projectId":"` + fromID + `","title":"mini-server","status":2,"completedTime":"` + doneAt + `"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/batch/task":
			var payload struct {
				Update []map[string]any `json:"update"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			patches = append(patches, payload.Update...)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/batch/taskProject":
			moved = true
			_, _ = w.Write([]byte(`{"id2etag":{},"id2error":{}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/project/"+toID+"/tasks":
			if !moved {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = w.Write([]byte(`[{"id":"` + taskID + `","projectId":"` + toID + `","title":"mini-server","status":0}]`))
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[]`))
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer server.Close()
	client := repositoryTestClient(server)
	if _, err := client.MoveTasks([]string{taskID}, fromID, toID); err != nil {
		t.Fatal(err)
	}
	if !moved || len(patches) != 2 {
		t.Fatalf("moved=%v patches=%v", moved, patches)
	}
	if patches[0]["status"] != float64(0) {
		t.Fatalf("first patch should reopen: %v", patches[0])
	}
	last := patches[1]
	if last["status"] != float64(2) || last["completedTime"] != doneAt || last["projectId"] != toID {
		t.Fatalf("restore patch = %v", last)
	}
}
