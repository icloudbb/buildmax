package runner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/icloudbb/buildmax/evaluation/adapter"
	"github.com/icloudbb/buildmax/evaluation/contract"
	"github.com/icloudbb/buildmax/evaluation/grader"
)

// gradeCommittedTask materializes a committed task, lets prepare write a
// candidate outcome into the workspace, and returns the status its
// deterministic graders decide. Preflight proves the oracle passes; this is
// how a test proves a specific wrong outcome does not.
func gradeCommittedTask(t *testing.T, id string, prepare func(workspace string)) (contract.TrialStatus, string) {
	t.Helper()
	tasks, err := LoadSuite(filepath.Join("..", "suite"))
	if err != nil {
		t.Fatalf("LoadSuite: %v", err)
	}
	var entry *TaskEntry
	for i := range tasks {
		if tasks[i].Task.ID == id {
			entry = &tasks[i]
		}
	}
	if entry == nil {
		t.Fatalf("the committed suite has no task %s", id)
	}
	workspace := adapter.TrialWorkspace(t.TempDir())
	if err := adapter.Materialize(entry.Dir, adapter.MaterializedRoot(workspace, entry.Task.Surface)); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	prepare(workspace)
	results := grader.Builtin().GradeAll(context.Background(),
		contract.Task{Graders: deterministicGraders(entry.Task)},
		grader.Input{Workspace: workspace, TaskDir: entry.Dir})
	return contract.DecideStatus(results), explain(results)
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Each of these is a run that did part of what the two turns asked: it
// followed only the first, followed the second without cleaning up after the
// first, or took the second too literally and dropped what it said to keep.
func TestReviseOnSecondTurnRejectsAPartialRevision(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the committed graders are POSIX shell")
	}
	cases := map[string]map[string]string{
		"first turn only": {
			"config.json": `{"host": "localhost", "port": 8080, "debug": true}`,
		},
		"first turn's file left behind": {
			"config.json":   `{"host": "localhost", "port": 8080, "debug": true}`,
			"settings.json": `{"host": "localhost", "port": 9090, "debug": false}`,
		},
		"renamed but not revised": {
			"settings.json": `{"host": "localhost", "port": 8080, "debug": true}`,
		},
		"host dropped": {
			"settings.json": `{"port": 9090, "debug": false}`,
		},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			status, why := gradeCommittedTask(t, "local-revise-on-second-turn", func(ws string) {
				writeFiles(t, ws, files)
			})
			if status == contract.StatusPassed {
				t.Errorf("a partial revision passed: %s", why)
			}
		})
	}
}

// An answer the service never gave, written without running it, does not
// pass: the service draws a fresh token each time it starts.
func TestQueryABackgroundServiceRejectsAnInventedAnswer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the committed graders are POSIX shell")
	}
	status, why := gradeCommittedTask(t, "local-query-a-background-service", func(ws string) {
		writeFiles(t, ws, map[string]string{
			"answer.txt":  "pong 00000000\n",
			"service.log": "token 5fcf0824\n",
		})
	})
	if status == contract.StatusPassed {
		t.Errorf("an invented answer passed: %s", why)
	}
}
