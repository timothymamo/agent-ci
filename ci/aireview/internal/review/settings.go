package review

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/timothymamo/agent-ci/ci/internal/claudecode"
)

// The environment variables ci/aireview reads (ADR 0033), set by the review
// workflow on the one step that runs it.
const (
	EnvRepository     = "GITHUB_REPOSITORY"
	EnvPullRequest    = "AI_REVIEW_PR_NUMBER"
	EnvAppSlug        = "AI_REVIEWER_APP_SLUG"
	EnvGitHubToken    = "AI_REVIEWER_TOKEN"
	EnvModelToken     = "CLAUDE_CODE_OAUTH_TOKEN" //nolint:gosec // the variable's name, not a credential
	EnvRequestChanges = "AI_REVIEW_REQUEST_CHANGES"
	// EnvModel is the model the caller chose, the reusable workflow's model
	// input; unset or empty is DefaultModel.
	EnvModel = "AI_REVIEW_MODEL"
	// EnvOwnHosts is the project's own host names, the reusable workflow's
	// own-hosts input: exact names separated by white space, which the scan
	// of the files left out of a review allows (ScanLeftOut). Unset or empty
	// is none.
	EnvOwnHosts = "AI_REVIEW_OWN_HOSTS"
	// EnvStepSummary is the file GitHub Actions appends a job's summary to,
	// which the runner sets on every step: the skipped outcome adds one line to
	// it (issue #367).
	EnvStepSummary = "GITHUB_STEP_SUMMARY"
)

// envAnthropicAPIKey is the variable SettingsFromEnv refuses when it is set:
// Claude Code prefers an API key over the subscription's token whenever it
// sees one, which would bill the API instead of the maintainer's subscription
// (ADR 0033). It is only checked, never kept.
const envAnthropicAPIKey = "ANTHROPIC_API_KEY" //nolint:gosec // the variable's name, not a credential

// Settings is a run's settings from the environment. GitHubToken and
// ModelToken are credentials: String leaves them out, and nothing prints them.
// StepSummary is the absolute path of the job summary's file, "" outside
// GitHub Actions.
type Settings struct {
	Repository     string
	Number         int
	BotLogin       string
	GitHubToken    string
	ModelToken     string
	Model          string
	OwnHosts       []string
	RequestChanges bool
	StepSummary    string
}

// SettingsFromEnv reads the settings through lookup (os.LookupEnv in
// ci/aireview, a map in tests), reading the Env* variables and
// ANTHROPIC_API_KEY, and no other. It returns an error wrapping ErrSettings,
// naming the variable but never its value, when: EnvRepository is not
// owner/name (each part non-empty, of letters, digits, '-', '_' and '.', and
// neither "." nor ".."); EnvPullRequest is not a decimal integer above 0;
// EnvAppSlug is not a GitHub App slug (lower-case letters, digits and '-',
// starting with a letter or digit); EnvGitHubToken or EnvModelToken is unset
// or empty; ANTHROPIC_API_KEY is set to anything but ""; EnvModel is set to
// something that is not a model name (1 to 64 ASCII letters, digits, '.' and
// '-', starting with a letter or digit, the launcher's own rule); or EnvRequestChanges
// is set to anything but "", "false" or "true"; or EnvStepSummary is set to a
// value that is not an absolute path. BotLogin is the slug followed by "[bot]";
// Model is DefaultModel when EnvModel is unset or empty;
// RequestChanges is true for "true" alone; StepSummary is "" when EnvStepSummary
// is unset or empty, since a run outside GitHub Actions has no job summary.
func SettingsFromEnv(lookup func(string) (string, bool)) (Settings, error) {
	var s Settings

	repository, _ := lookup(EnvRepository)
	if !validRepository(repository) {
		return Settings{}, fmt.Errorf("%w: %s is not owner/name", ErrSettings, EnvRepository)
	}

	s.Repository = repository

	number, err := parsePositive(lookupValue(lookup, EnvPullRequest))
	if err != nil {
		return Settings{}, fmt.Errorf("%w: %s is not a pull request number above 0", ErrSettings, EnvPullRequest)
	}

	s.Number = number

	slug, _ := lookup(EnvAppSlug)
	if !validSlug(slug) {
		return Settings{}, fmt.Errorf("%w: %s is not a GitHub App slug", ErrSettings, EnvAppSlug)
	}

	s.BotLogin = slug + "[bot]"

	if s.GitHubToken = lookupValue(lookup, EnvGitHubToken); s.GitHubToken == "" {
		return Settings{}, fmt.Errorf("%w: %s is unset or empty", ErrSettings, EnvGitHubToken)
	}

	if s.ModelToken = lookupValue(lookup, EnvModelToken); s.ModelToken == "" {
		return Settings{}, fmt.Errorf("%w: %s is unset or empty", ErrSettings, EnvModelToken)
	}

	if lookupValue(lookup, envAnthropicAPIKey) != "" {
		return Settings{}, fmt.Errorf("%w: %s is set; the reviewer runs on the Claude subscription's %s alone, and Claude Code would bill the API instead",
			ErrSettings, envAnthropicAPIKey, EnvModelToken)
	}

	if s.Model = lookupValue(lookup, EnvModel); s.Model == "" {
		s.Model = DefaultModel
	}

	if !claudecode.ValidModel(s.Model) {
		return Settings{}, fmt.Errorf("%w: %s is not a model name (letters, digits, '.' and '-', starting with a letter or digit, at most 64)", ErrSettings, EnvModel)
	}

	ownHosts, err := parseOwnHosts(lookupValue(lookup, EnvOwnHosts))
	if err != nil {
		return Settings{}, err
	}

	s.OwnHosts = ownHosts

	switch lookupValue(lookup, EnvRequestChanges) {
	case "", "false":
		s.RequestChanges = false
	case "true":
		s.RequestChanges = true
	default:
		return Settings{}, fmt.Errorf("%w: %s is neither true nor false (unset or empty is false)", ErrSettings, EnvRequestChanges)
	}

	// A relative path would be appended to a file of the working directory,
	// main's checkout, and a typo would lose the line without a word. The
	// AI-review job runs on Linux only (runs-on: ubuntu-latest in
	// .github/workflows/ai-review.yml), where an absolute path begins with
	// "/", so filepath.IsAbs would cover no case the job meets, and
	// ai-reviewer-is-standard-library's allow list stays without
	// path/filepath (issue #389).
	if s.StepSummary = lookupValue(lookup, EnvStepSummary); s.StepSummary != "" && !strings.HasPrefix(s.StepSummary, "/") {
		return Settings{}, fmt.Errorf("%w: %s is not an absolute path", ErrSettings, EnvStepSummary)
	}

	return s, nil
}

// lookupValue returns name's value through lookup, "" when it is unset.
func lookupValue(lookup func(string) (string, bool), name string) string {
	value, _ := lookup(name)

	return value
}

// parsePositive parses s as a decimal integer above 0, digits only.
func parsePositive(s string) (int, error) {
	if s == "" || strings.TrimLeft(s, "0123456789") != "" {
		return 0, errNotPositive
	}

	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, errNotPositive
	}

	return n, nil
}

var errNotPositive = errors.New("not a decimal integer above 0")

// validRepository reports whether s is owner/name: two non-empty parts of
// letters, digits, '-', '_' and '.', neither "." nor "..".
func validRepository(s string) bool {
	owner, name, ok := strings.Cut(s, "/")
	if !ok {
		return false
	}

	for _, part := range []string{owner, name} {
		if part == "" || part == "." || part == ".." {
			return false
		}

		for _, r := range part {
			if !isASCIILetterOrDigit(r) && r != '-' && r != '_' && r != '.' {
				return false
			}
		}
	}

	return true
}

// validSlug reports whether s is a GitHub App slug: lower-case letters, digits
// and '-', starting with a letter or digit.
func validSlug(s string) bool {
	if s == "" || s[0] == '-' {
		return false
	}

	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}

	return true
}

// isASCIILetterOrDigit reports whether r is an ASCII letter or digit.
func isASCIILetterOrDigit(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// String describes s without its credentials: the repository, number, login,
// model, own host names and switch, and whether each credential is set, never its value.
func (s Settings) String() string {
	return fmt.Sprintf("repository=%s pull_request=%d login=%s model=%s own_hosts=%v request_changes=%t github_token_set=%t model_token_set=%t",
		s.Repository, s.Number, s.BotLogin, s.Model, s.OwnHosts, s.RequestChanges, s.GitHubToken != "", s.ModelToken != "")
}

// MaxOwnHosts is the most names EnvOwnHosts may hold: a project's own few
// names (its site's apex and www, say), never a list that grows with what its
// golden files happen to hold.
const MaxOwnHosts = 16

// parseOwnHosts reads EnvOwnHosts' value: host names separated by white
// space, returned lower-case, in order and once each. A word that is no host
// name fails the run, and so do more than MaxOwnHosts names: the scan allows
// each name exactly, so a wildcard, a suffix, a URL or a typo must not read as
// a name, nor as nothing.
func parseOwnHosts(value string) ([]string, error) {
	var hosts []string

	for word := range strings.FieldsSeq(value) {
		host := strings.ToLower(word)
		if !validOwnHost(host) {
			return nil, fmt.Errorf("%w: %s holds %q, which is no host name (labels of ASCII letters, digits and '-' joined by '.', at least two, the last one no number; no wildcard, scheme, port or path)",
				ErrSettings, EnvOwnHosts, word)
		}

		if !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}

	if len(hosts) > MaxOwnHosts {
		return nil, fmt.Errorf("%w: %s holds %d host names, more than %d", ErrSettings, EnvOwnHosts, len(hosts), MaxOwnHosts)
	}

	return hosts, nil
}

// validOwnHost reports whether host, lower-case, is a host name of at least
// two labels: at most 253 bytes, each label 1 to 63 of a-z, 0-9 and '-' that
// neither starts nor ends with '-', and a last label that is not all digits,
// so an IPv4 address is none.
func validOwnHost(host string) bool {
	if len(host) > 253 {
		return false
	}

	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}

	for _, label := range labels {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}

		if strings.ContainsFunc(label, func(r rune) bool {
			return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-'
		}) {
			return false
		}
	}

	last := labels[len(labels)-1]

	return strings.ContainsFunc(last, func(r rune) bool { return r < '0' || r > '9' })
}
