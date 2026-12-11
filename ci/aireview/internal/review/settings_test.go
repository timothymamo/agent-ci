package review_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/timothymamo/agent-ci/ci/aireview/internal/review"
)

// anthropicAPIKeyVar is the variable the reviewer refuses: a set
// ANTHROPIC_API_KEY switches Claude Code from the maintainer's subscription to
// pay-as-you-go billing, so the program will not run beside one (ADR 0033).
const anthropicAPIKeyVar = "ANTHROPIC_API_KEY"

// stepSummaryVar is the file GitHub Actions appends a job's summary to. A
// skipped run adds one line there, so the run says the review was skipped away
// from its log too (issue #367).
const stepSummaryVar = "GITHUB_STEP_SUMMARY"

// settingsLookup returns the lookup function the tests pass to
// SettingsFromEnv: a map in place of os.LookupEnv, which the library never calls
// itself.
func settingsLookup(env map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := env[name]

		return value, ok
	}
}

// validEnv is a complete environment of the reviewer's settings: the
// subscription token, and an ANTHROPIC_API_KEY that is set but empty, which is
// no key at all.
func validEnv() map[string]string {
	return map[string]string{
		review.EnvRepository:     "owner/name",
		review.EnvPullRequest:    "42",
		review.EnvAppSlug:        "example-reviewer",
		review.EnvGitHubToken:    testToken,
		review.EnvModelToken:     testModelToken,
		review.EnvRequestChanges: "true",
		anthropicAPIKeyVar:       "",
	}
}

// TestSettingsFromEnvReadsTheReviewersSettings pins the environment of ADR
// 0033: the repository, the pull request's number, the reviewer's login
// (<slug>[bot]), the two credentials, the Claude subscription's OAuth token and
// the AI_REVIEW_REQUEST_CHANGES switch.
func TestSettingsFromEnvReadsTheReviewersSettings(t *testing.T) {
	t.Parallel()

	got, err := review.SettingsFromEnv(settingsLookup(validEnv()))
	if err != nil {
		t.Fatalf("SettingsFromEnv: %v", err)
	}

	want := review.Settings{
		Repository:     "owner/name",
		Number:         42,
		BotLogin:       "example-reviewer[bot]",
		GitHubToken:    testToken,
		ModelToken:     testModelToken,
		Model:          review.DefaultModel,
		RequestChanges: true,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SettingsFromEnv (-want +got):\n%s", diff)
	}
}

// TestSettingsFromEnvReadsTheSwitch pins the switch's default (ADR 0033):
// change requests are on for "true" alone; unset, empty and "false" keep the
// reviewer at comments, so a typo fails the run instead of reading as either.
func TestSettingsFromEnvReadsTheSwitch(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		value string
		unset bool
		want  bool
	}{
		{name: "true", value: "true", want: true},
		{name: "false", value: "false", want: false},
		{name: "empty", value: "", want: false},
		{name: "unset", unset: true, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := validEnv()
			if tc.unset {
				delete(env, review.EnvRequestChanges)
			} else {
				env[review.EnvRequestChanges] = tc.value
			}

			got, err := review.SettingsFromEnv(settingsLookup(env))
			if err != nil {
				t.Fatalf("SettingsFromEnv: %v", err)
			}

			if got.RequestChanges != tc.want {
				t.Errorf("RequestChanges = %t for %q, want %t", got.RequestChanges, tc.value, tc.want)
			}
		})
	}
}

// TestSettingsFromEnvAcceptsNoAnthropicAPIKey pins that only a set
// ANTHROPIC_API_KEY fails the run (ADR 0033): Claude Code prefers one over the
// subscription whenever it is set, so an unset or empty one is the state the
// reviewer runs in.
func TestSettingsFromEnvAcceptsNoAnthropicAPIKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		mutate func(map[string]string)
	}{
		{name: "unset", mutate: func(env map[string]string) { delete(env, anthropicAPIKeyVar) }},
		{name: "set but empty", mutate: func(env map[string]string) { env[anthropicAPIKeyVar] = "" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := validEnv()
			tc.mutate(env)

			settings, err := review.SettingsFromEnv(settingsLookup(env))
			if err != nil {
				t.Fatalf("SettingsFromEnv with ANTHROPIC_API_KEY %s: %v; want the settings", tc.name, err)
			}

			if settings.ModelToken != testModelToken {
				t.Errorf("ModelToken = %q, want %q", settings.ModelToken, testModelToken)
			}
		})
	}
}

// TestSettingsFromEnvReadsTheStepSummary pins the job summary's file (issue
// #367, ADR 0033): the skipped outcome appends one line to $GITHUB_STEP_SUMMARY,
// which the workflow sets to a path. It is optional — a run outside Actions has
// none, and a skipped review is no failure there — and a value that is no
// absolute path fails the run with ErrSettings, before anything is read or
// posted, so a typo cannot silently lose the line.
func TestSettingsFromEnvReadsTheStepSummary(t *testing.T) {
	t.Parallel()

	const absolute = "/tmp/ai-review-step-summary"

	cases := []struct {
		name    string
		value   string
		unset   bool
		want    string
		wantErr bool
	}{
		{name: "an absolute path", value: absolute, want: absolute},
		{name: "unset", unset: true, want: ""},
		{name: "a relative path", value: "step-summary.md", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := validEnv()

			if tc.unset {
				delete(env, stepSummaryVar)
			} else {
				env[stepSummaryVar] = tc.value
			}

			settings, err := review.SettingsFromEnv(settingsLookup(env))

			if tc.wantErr {
				if !errors.Is(err, review.ErrSettings) {
					t.Fatalf("SettingsFromEnv with %s = %q = %+v, %v; want an error wrapping ErrSettings", stepSummaryVar, tc.value, settings, err)
				}

				if !strings.Contains(err.Error(), stepSummaryVar) {
					t.Errorf("the error %q does not name the variable %s", err, stepSummaryVar)
				}

				return
			}

			if err != nil {
				t.Fatalf("SettingsFromEnv with %s %s: %v", stepSummaryVar, tc.name, err)
			}

			if settings.StepSummary != tc.want {
				t.Errorf("Settings.StepSummary = %q, want %q", settings.StepSummary, tc.want)
			}
		})
	}
}

// TestSettingsFromEnvReadsTheModel pins the model input of the reusable
// workflow: AI_REVIEW_MODEL names the model, and unset or empty is
// DefaultModel, so a caller that names none gets the reviewer's own choice.
func TestSettingsFromEnvReadsTheModel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		value string
		unset bool
		want  string
	}{
		{name: "a model the caller names", value: "claude-opus-5-5", want: "claude-opus-5-5"},
		{name: "a dated model name", value: "claude-haiku-5.5-20261001", want: "claude-haiku-5.5-20261001"},
		{name: "empty", value: "", want: review.DefaultModel},
		{name: "unset", unset: true, want: review.DefaultModel},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := validEnv()
			if !tc.unset {
				env[review.EnvModel] = tc.value
			}

			got, err := review.SettingsFromEnv(settingsLookup(env))
			if err != nil {
				t.Fatalf("SettingsFromEnv: %v", err)
			}

			if got.Model != tc.want {
				t.Errorf("Model = %q for %q, want %q", got.Model, tc.value, tc.want)
			}
		})
	}
}

// TestSettingsFromEnvRefusesBadSettings pins what fails a run before anything is
// read or posted, and that the failure names the variable without printing a
// credential: a repository that is not owner/name, a pull request number that is
// not a decimal above 0, an invalid App slug, a missing or empty credential, and
// a switch value that is neither "" nor "false" nor "true".
func TestSettingsFromEnvRefusesBadSettings(t *testing.T) {
	t.Parallel()

	set := func(name, value string) func(map[string]string) {
		return func(env map[string]string) { env[name] = value }
	}
	unset := func(name string) func(map[string]string) {
		return func(env map[string]string) { delete(env, name) }
	}

	cases := []struct {
		name    string
		mutate  func(map[string]string)
		wantVar string
	}{
		{name: "a repository without a name", mutate: set(review.EnvRepository, "owner"), wantVar: review.EnvRepository},
		{name: "a repository without an owner", mutate: set(review.EnvRepository, "/name"), wantVar: review.EnvRepository},
		{name: "a repository with three parts", mutate: set(review.EnvRepository, "owner/name/extra"), wantVar: review.EnvRepository},
		{name: "a repository with a space", mutate: set(review.EnvRepository, "own er/name"), wantVar: review.EnvRepository},
		{name: "a repository with a .. part", mutate: set(review.EnvRepository, "owner/.."), wantVar: review.EnvRepository},
		{name: "a repository that is a dot", mutate: set(review.EnvRepository, "."), wantVar: review.EnvRepository},
		{name: "no repository", mutate: unset(review.EnvRepository), wantVar: review.EnvRepository},
		{name: "pull request 0", mutate: set(review.EnvPullRequest, "0"), wantVar: review.EnvPullRequest},
		{name: "a negative pull request", mutate: set(review.EnvPullRequest, "-1"), wantVar: review.EnvPullRequest},
		{name: "a pull request that is not a number", mutate: set(review.EnvPullRequest, "seven"), wantVar: review.EnvPullRequest},
		{name: "a pull request that is a decimal", mutate: set(review.EnvPullRequest, "4.2"), wantVar: review.EnvPullRequest},
		{name: "no pull request", mutate: unset(review.EnvPullRequest), wantVar: review.EnvPullRequest},
		{name: "a slug with an upper-case letter", mutate: set(review.EnvAppSlug, "Example-Reviewer"), wantVar: review.EnvAppSlug},
		{name: "a slug that starts with a dash", mutate: set(review.EnvAppSlug, "-reviewer"), wantVar: review.EnvAppSlug},
		{name: "a slug with an underscore", mutate: set(review.EnvAppSlug, "example_reviewer"), wantVar: review.EnvAppSlug},
		{name: "a slug with a space", mutate: set(review.EnvAppSlug, "example reviewer"), wantVar: review.EnvAppSlug},
		{name: "no slug", mutate: unset(review.EnvAppSlug), wantVar: review.EnvAppSlug},
		{name: "no token", mutate: unset(review.EnvGitHubToken), wantVar: review.EnvGitHubToken},
		{name: "an empty token", mutate: set(review.EnvGitHubToken, ""), wantVar: review.EnvGitHubToken},
		{name: "no model token", mutate: unset(review.EnvModelToken), wantVar: review.EnvModelToken},
		{name: "an empty model token", mutate: set(review.EnvModelToken, ""), wantVar: review.EnvModelToken},
		{name: "an Anthropic API key is set", mutate: set(anthropicAPIKeyVar, testAPIKey), wantVar: anthropicAPIKeyVar},
		{name: "a model with a space", mutate: set(review.EnvModel, "claude opus"), wantVar: review.EnvModel},
		{name: "a model that reads as a flag's value", mutate: set(review.EnvModel, "claude;--tools=Bash"), wantVar: review.EnvModel},
		{name: "a model that reads as a flag", mutate: set(review.EnvModel, "--tools"), wantVar: review.EnvModel},
		{name: "a model that starts with a dot", mutate: set(review.EnvModel, ".claude"), wantVar: review.EnvModel},
		{name: "a model with an underscore", mutate: set(review.EnvModel, "claude_opus"), wantVar: review.EnvModel},
		{name: "a model of 65 bytes", mutate: set(review.EnvModel, strings.Repeat("a", 65)), wantVar: review.EnvModel},
		{name: "a switch value of yes", mutate: set(review.EnvRequestChanges, "yes"), wantVar: review.EnvRequestChanges},
		{name: "a switch value of TRUE", mutate: set(review.EnvRequestChanges, "TRUE"), wantVar: review.EnvRequestChanges},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := validEnv()
			tc.mutate(env)

			settings, err := review.SettingsFromEnv(settingsLookup(env))
			if !errors.Is(err, review.ErrSettings) {
				t.Fatalf("SettingsFromEnv = %+v, %v; want an error wrapping ErrSettings", settings, err)
			}

			if !strings.Contains(err.Error(), tc.wantVar) {
				t.Errorf("the error %q does not name the variable %s", err, tc.wantVar)
			}

			for _, credential := range []string{testToken, testModelToken, testAPIKey} {
				if strings.Contains(err.Error(), credential) {
					t.Errorf("the error %q prints the credential %q", err, credential)
				}
			}
		})
	}
}

// TestSettingsStringPrintsNoCredential pins that the settings can be logged: the
// description names the repository and never the token, the subscription's OAuth
// token or an API key.
func TestSettingsStringPrintsNoCredential(t *testing.T) {
	t.Parallel()

	settings := review.Settings{
		Repository:     "owner/name",
		Number:         42,
		BotLogin:       testBotLogin,
		GitHubToken:    testToken,
		ModelToken:     testModelToken,
		Model:          review.DefaultModel,
		RequestChanges: true,
	}

	got := settings.String()

	for _, credential := range []string{testToken, testModelToken} {
		if strings.Contains(got, credential) {
			t.Errorf("Settings.String() = %q, which prints the credential %q", got, credential)
		}
	}

	if !strings.Contains(got, "model="+settings.Model) {
		t.Errorf("Settings.String() = %q, which does not name the model %q: the job's log says which model a review asked", got, settings.Model)
	}

	if !strings.Contains(got, settings.Repository) {
		t.Errorf("Settings.String() = %q, which does not name the repository %q", got, settings.Repository)
	}
}

// TestSettingsFromEnvReadsTheOwnHosts pins the caller's own-hosts input: the
// project's own host names, separated by white space, which the scan of the
// files left out of a review then allows exactly. Unset or empty is none. The
// names are kept lower-case, as the scan compares them, in the caller's order
// and once each.
func TestSettingsFromEnvReadsTheOwnHosts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value *string
		want  []string
	}{
		{name: "unset"},
		{name: "empty", value: new("")},
		{name: "white space alone", value: new(" \n\t ")},
		{name: "one name", value: new("acme-widgets.com"), want: []string{"acme-widgets.com"}},
		{
			name:  "two names, any white space between and around them",
			value: new("  acme-widgets.com\n\twww.acme-widgets.com "),
			want:  []string{"acme-widgets.com", "www.acme-widgets.com"},
		},
		{name: "upper case is the same name", value: new("WWW.Acme-Widgets.COM"), want: []string{"www.acme-widgets.com"}},
		{
			name:  "a name given twice is kept once",
			value: new("acme-widgets.com www.acme-widgets.com ACME-WIDGETS.COM"),
			want:  []string{"acme-widgets.com", "www.acme-widgets.com"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := validEnv()
			if tc.value != nil {
				env[review.EnvOwnHosts] = *tc.value
			}

			got, err := review.SettingsFromEnv(settingsLookup(env))
			if err != nil {
				t.Fatalf("SettingsFromEnv: %v", err)
			}

			if diff := cmp.Diff(tc.want, got.OwnHosts, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("Settings.OwnHosts (-want +got):\n%s", diff)
			}
		})
	}
}

// TestSettingsFromEnvRefusesWhatIsNoHostName pins that the own-hosts input
// holds exact host names and nothing wider: a wildcard, a URL, a bare label,
// an IP address or a suffix would allow names the project never listed, and a
// typo that reads as none of them fails the run instead of silently allowing
// nothing. The list is capped, so it stays a project's few names and never
// grows into an allow list of whatever a golden file holds.
func TestSettingsFromEnvRefusesWhatIsNoHostName(t *testing.T) {
	t.Parallel()

	tooMany := make([]string, 0, review.MaxOwnHosts+1)
	for i := range review.MaxOwnHosts + 1 {
		tooMany = append(tooMany, fmt.Sprintf("host-%d.acme-widgets.com", i))
	}

	tests := []struct {
		name  string
		value string
	}{
		{name: "a wildcard", value: "*.acme-widgets.com"},
		{name: "a suffix", value: ".acme-widgets.com"},
		{name: "a trailing dot", value: "acme-widgets.com."},
		{name: "a URL", value: "https://acme-widgets.com"},
		{name: "a path", value: "acme-widgets.com/docs"},
		{name: "a port", value: "acme-widgets.com:443"},
		{name: "an address", value: "info@acme-widgets.com"},
		{name: "a bare label", value: "localhost"},
		{name: "an IP address", value: "192.0.2.10"},
		{name: "an empty label", value: "acme..com"},
		{name: "a label that starts with a hyphen", value: "-acme.com"},
		{name: "a label that ends with a hyphen", value: "acme-.com"},
		{name: "a label over 63 characters", value: strings.Repeat("a", 64) + ".com"},
		{name: "a name over 253 characters", value: strings.Repeat(strings.Repeat("a", 60)+".", 5) + "com"},
		{name: "a comma between names", value: "acme-widgets.com,www.acme-widgets.com"},
		{name: "a letter outside ASCII", value: "acm\u00e9-widgets.com"},
		{name: "one bad name among good ones", value: "acme-widgets.com *.acme-widgets.com"},
		{name: "more names than the cap", value: strings.Join(tooMany, " ")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := validEnv()
			env[review.EnvOwnHosts] = tc.value

			got, err := review.SettingsFromEnv(settingsLookup(env))
			if !errors.Is(err, review.ErrSettings) {
				t.Fatalf("SettingsFromEnv with %s = %q: error %v, want one wrapping ErrSettings", review.EnvOwnHosts, tc.value, err)
			}

			if !strings.Contains(err.Error(), review.EnvOwnHosts) {
				t.Errorf("SettingsFromEnv's error %q does not name %s", err, review.EnvOwnHosts)
			}

			if diff := cmp.Diff(review.Settings{}, got); diff != "" {
				t.Errorf("SettingsFromEnv returned settings beside its error (-want +got):\n%s", diff)
			}
		})
	}
}

// TestSettingsStringNamesTheOwnHosts pins that the job's log says which names
// the scan allowed: they are the caller's public configuration, no credential.
func TestSettingsStringNamesTheOwnHosts(t *testing.T) {
	t.Parallel()

	settings := review.Settings{Repository: "owner/name", Number: 42, OwnHosts: []string{"acme-widgets.com", "www.acme-widgets.com"}}

	if got, want := settings.String(), "own_hosts=[acme-widgets.com www.acme-widgets.com]"; !strings.Contains(got, want) {
		t.Errorf("Settings.String() = %q, which does not hold %q", got, want)
	}
}
