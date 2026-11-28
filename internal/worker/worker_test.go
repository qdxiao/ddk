package worker

import (
	"strings"
	"testing"

	"github.com/qdxiao/ddk/internal/model"
)

func TestTaskPromptRequiresExplicitOutcome(t *testing.T) {
	prompt := TaskPrompt(model.DelegatedTask{ID: "task_1", Title: "Review", Objective: "Review code", ExpectedOutput: "Findings", AllowRedelegation: true, MaxDepth: 2})
	for _, expected := range []string{"task_1", "Review code", "ddk_task_status", "own SessionStart identity", "ddk_submit_task_result", "ddk_fail_task", "parent_task_id=task_1", "review and accept every required child"} {
		if !strings.Contains(prompt, expected) {
			t.Fatalf("prompt does not contain %q: %s", expected, prompt)
		}
	}
}

func TestReviewAndRevisionPromptsPreservePeerResponsibility(t *testing.T) {
	task := model.DelegatedTask{ID: "task_1", Title: "Review", Attempt: 2, RevisionCount: 1, MaxRevisions: 3, ReviewFeedback: "Add evidence"}
	for _, expected := range []string{"task_1", "ddk_accept_task_result", "ddk_request_task_revision", "all required delegated tasks are accepted"} {
		if prompt := ResultPrompt(task); !strings.Contains(prompt, expected) {
			t.Fatalf("result prompt does not contain %q: %s", expected, prompt)
		}
	}
	for _, expected := range []string{"task_1", "Add evidence", "ddk_submit_task_result", "1 of 3"} {
		if prompt := RevisionPrompt(task); !strings.Contains(prompt, expected) {
			t.Fatalf("revision prompt does not contain %q: %s", expected, prompt)
		}
	}
	task.Error = "source unavailable"
	for _, expected := range []string{"task_1", "source unavailable", "ddk_task_status", "required expert dependency"} {
		if prompt := FailurePrompt(task); !strings.Contains(prompt, expected) {
			t.Fatalf("failure prompt does not contain %q: %s", expected, prompt)
		}
	}
}
