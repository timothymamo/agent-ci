// Pins the model the AI reviewer asks when its caller names none: Claude Sonnet 5.5, shift2eu's choice (its issue
// #779). The launcher passes the model with --model, and the test names the ID rather than reading it back: a change
// of the vendor's default must not pass for the reviewer's default unnoticed.
package review_test

import (
	"testing"
	"time"

	"github.com/timothymamo/agent-ci/ci/aireview/internal/review"
)

// TestDefaultModelIsSonnet pins review.DefaultModel.
func TestDefaultModelIsSonnet(t *testing.T) {
	t.Parallel()

	const want = "claude-sonnet-5-5"

	if review.DefaultModel != want {
		t.Errorf("review.DefaultModel is %q, want %q: the reviewer's default model is a decision of the maintainer's", review.DefaultModel, want)
	}
}

// TestClaudeCLIAsksTheModelItWasGiven pins that the model NewClaudeCLI is
// given is the one the CLI is told with --model: the reusable workflow's model
// input reaches the CLI, and not DefaultModel in its place.
func TestClaudeCLIAsksTheModelItWasGiven(t *testing.T) {
	t.Parallel()

	const model = "claude-opus-5-5"

	cli, rec := newFakeClaudeCLI(t, claudeFake{stdout: cliSuccess})

	if _, err := review.NewClaudeCLI(cli, fakeOAuthToken, model, 30*time.Second).Ask(t.Context(), review.Prompt{System: "s", User: "u"}); err != nil {
		t.Fatalf("Ask: %v", err)
	}

	value, ok := valueAfter(rec.args(t), "--model")
	if !ok || value != model {
		t.Errorf("--model is followed by %q (present: %t), want %q", value, ok, model)
	}
}
