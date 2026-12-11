package main

import (
	"errors"
	"io/fs"
	"maps"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/timothymamo/agent-ci/ci/aireview/internal/review"
)

// instructionFiles is a default branch's checkout with every file the reviewer
// reads: CLAUDE.md, the two skills, and the PROJECT.md beside each skill.
func instructionFiles() map[string]string {
	return map[string]string{
		claudeMDPath:             "CLAUDE-MD",
		reviewChangePath:         "REVIEW-CHANGE-SKILL",
		reviewChangeProjectPath:  "REVIEW-CHANGE-PROJECT",
		securityAuditPath:        "SECURITY-AUDIT-SKILL",
		securityAuditProjectPath: "SECURITY-AUDIT-PROJECT",
	}
}

// TestReadInstructionsReadsEachProjectFile pins that a skill's PROJECT.md, the
// project's own rules for that skill, reaches the review beside its SKILL.md:
// the skill tells its reader to read the file, and the model has no tool to do
// so, so the program reads it. The checkout is a fake: a map read by the
// function readInstructions is given in place of os.ReadFile, so no test
// changes the working directory.
func TestReadInstructionsReadsEachProjectFile(t *testing.T) {
	t.Parallel()

	got, err := readInstructions(fakeCheckout(instructionFiles(), nil))
	if err != nil {
		t.Fatalf("readInstructions() with every file present: %v", err)
	}

	want := review.Instructions{
		ClaudeMD:             "CLAUDE-MD",
		ReviewChangeSkill:    "REVIEW-CHANGE-SKILL",
		ReviewChangeProject:  "REVIEW-CHANGE-PROJECT",
		SecurityAuditSkill:   "SECURITY-AUDIT-SKILL",
		SecurityAuditProject: "SECURITY-AUDIT-PROJECT",
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("readInstructions() (-want +got):\n%s", diff)
	}
}

// TestReadInstructionsGoesOnWithoutAProjectFile pins that a PROJECT.md is the
// project's choice: a default branch without one is reviewed with the skill
// alone, as the skill itself says ("if PROJECT.md exists"), and the other
// skill's PROJECT.md is still read.
func TestReadInstructionsGoesOnWithoutAProjectFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		missing string
		want    review.Instructions
	}{
		{
			name:    "no review-change PROJECT.md",
			missing: reviewChangeProjectPath,
			want: review.Instructions{
				ClaudeMD:             "CLAUDE-MD",
				ReviewChangeSkill:    "REVIEW-CHANGE-SKILL",
				SecurityAuditSkill:   "SECURITY-AUDIT-SKILL",
				SecurityAuditProject: "SECURITY-AUDIT-PROJECT",
			},
		},
		{
			name:    "no security-audit PROJECT.md",
			missing: securityAuditProjectPath,
			want: review.Instructions{
				ClaudeMD:            "CLAUDE-MD",
				ReviewChangeSkill:   "REVIEW-CHANGE-SKILL",
				ReviewChangeProject: "REVIEW-CHANGE-PROJECT",
				SecurityAuditSkill:  "SECURITY-AUDIT-SKILL",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			files := instructionFiles()
			delete(files, tc.missing)

			got, err := readInstructions(fakeCheckout(files, nil))
			if err != nil {
				t.Fatalf("readInstructions() without %s: %v, want no error: a project need not have the file", tc.missing, err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("readInstructions() without %s (-want +got):\n%s", tc.missing, diff)
			}
		})
	}
}

// TestReadInstructionsFailsOnAFileItCannotRead pins the two ways a review must
// not go on with part of its instructions: CLAUDE.md or a SKILL.md that the
// default branch lacks, and a PROJECT.md that is there but cannot be read
// (any error but "does not exist"). Each failure names the file.
func TestReadInstructionsFailsOnAFileItCannotRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		path    string
		missing bool
		wantErr error
	}{
		{name: "CLAUDE.md missing", path: claudeMDPath, missing: true, wantErr: fs.ErrNotExist},
		{name: "review-change SKILL.md missing", path: reviewChangePath, missing: true, wantErr: fs.ErrNotExist},
		{name: "security-audit SKILL.md missing", path: securityAuditPath, missing: true, wantErr: fs.ErrNotExist},
		{name: "review-change PROJECT.md unreadable", path: reviewChangeProjectPath, wantErr: fs.ErrPermission},
		{name: "security-audit PROJECT.md unreadable", path: securityAuditProjectPath, wantErr: fs.ErrPermission},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			files := instructionFiles()
			unreadable := map[string]error{}

			if tc.missing {
				delete(files, tc.path)
			} else {
				unreadable[tc.path] = fs.ErrPermission
			}

			got, err := readInstructions(fakeCheckout(files, unreadable))
			if err == nil {
				t.Fatalf("readInstructions() with %s: no error, want one: a review never goes on without part of its instructions", tc.name)
			}

			if !errors.Is(err, tc.wantErr) {
				t.Errorf("readInstructions() error %q does not wrap %v, the read's own error", err, tc.wantErr)
			}

			if !strings.Contains(err.Error(), tc.path) {
				t.Errorf("readInstructions() error %q does not name %s, so the failed run does not say which file it could not read", err, tc.path)
			}

			if diff := cmp.Diff(review.Instructions{}, got); diff != "" {
				t.Errorf("readInstructions() with %s returned instructions (-want +got):\n%s", tc.name, diff)
			}
		})
	}
}

// fakeCheckout returns a read function over files: a path in unreadable
// answers its error, and a path in neither answers an error wrapping
// fs.ErrNotExist, as os.ReadFile does.
func fakeCheckout(files map[string]string, unreadable map[string]error) func(string) ([]byte, error) {
	files = maps.Clone(files)

	return func(name string) ([]byte, error) {
		if err, ok := unreadable[name]; ok {
			return nil, &fs.PathError{Op: "open", Path: name, Err: err}
		}

		content, ok := files[name]
		if !ok {
			return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
		}

		return []byte(content), nil
	}
}
