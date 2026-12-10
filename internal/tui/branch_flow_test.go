package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBranchSwitchPromptStashesChanges drives the branch picker with a dirty
// worktree, chooses the stash option, and confirms the changes stay in the
// stash while the target branch starts clean.
func TestBranchSwitchPromptStashesChanges(t *testing.T) {
	dir := newFlowRepo(t, 0)
	flowGit(t, dir, "switch", "-q", "main")
	writeDirtyBranchFile(t, dir, "dirty.txt")

	m := newFlowModel(t, dir)
	m = selectBranch(t, m, "feature")
	m = drive(t, m, enter())
	if m.mode != "switch-branch-changes" {
		t.Fatalf("after enter, mode = %q, want switch-branch-changes", m.mode)
	}
	if m.pendingBranch != "feature" {
		t.Fatalf("pendingBranch = %q, want feature", m.pendingBranch)
	}
	header := m.header()
	for _, want := range []string{"Uncommitted changes", "carry changes", "stash changes"} {
		if !strings.Contains(header, want) {
			t.Fatalf("prompt = %q, want %q", header, want)
		}
	}

	m = drive(t, m, key("s"))
	if m.err != nil {
		t.Fatalf("stash switch returned error: %v", m.err)
	}
	if branch := strings.TrimSpace(flowGit(t, dir, "branch", "--show-current")); branch != "feature" {
		t.Fatalf("branch = %q, want feature", branch)
	}
	if status := strings.TrimSpace(flowGit(t, dir, "status", "--porcelain")); status != "" {
		t.Fatalf("status = %q, want clean worktree", status)
	}
	stashes := flowGit(t, dir, "stash", "list")
	if !strings.Contains(stashes, "gitm8: stash before switching to feature") {
		t.Fatalf("stash list = %q, want branch-switch stash", stashes)
	}
}

// TestBranchSwitchPromptCarriesChanges chooses the carry option and confirms
// the dirty file follows the user to the target branch.
func TestBranchSwitchPromptCarriesChanges(t *testing.T) {
	dir := newFlowRepo(t, 0)
	flowGit(t, dir, "switch", "-q", "main")
	writeDirtyBranchFile(t, dir, "carried.txt")

	m := newFlowModel(t, dir)
	m = selectBranch(t, m, "feature")
	m = drive(t, m, enter())
	if m.mode != "switch-branch-changes" {
		t.Fatalf("after enter, mode = %q, want switch-branch-changes", m.mode)
	}

	m = drive(t, m, key("c"))
	if m.err != nil {
		t.Fatalf("carry switch returned error: %v", m.err)
	}
	if branch := strings.TrimSpace(flowGit(t, dir, "branch", "--show-current")); branch != "feature" {
		t.Fatalf("branch = %q, want feature", branch)
	}
	content, err := os.ReadFile(filepath.Join(dir, "carried.txt"))
	if err != nil {
		t.Fatalf("read carried file: %v", err)
	}
	if string(content) != "dirty\n" {
		t.Fatalf("carried file = %q, want dirty", content)
	}
	if stashes := strings.TrimSpace(flowGit(t, dir, "stash", "list")); stashes != "" {
		t.Fatalf("stash list = %q, want empty after carry", stashes)
	}
}

// TestBranchSwitchCleanTreeSwitchesImmediately confirms the prompt only appears
// when the worktree has local changes.
func TestBranchSwitchCleanTreeSwitchesImmediately(t *testing.T) {
	dir := newFlowRepo(t, 0)
	flowGit(t, dir, "switch", "-q", "main")

	m := newFlowModel(t, dir)
	m = selectBranch(t, m, "feature")
	m = drive(t, m, enter())
	if m.mode != "review" {
		t.Fatalf("after clean enter, mode = %q, want review", m.mode)
	}
	if branch := strings.TrimSpace(flowGit(t, dir, "branch", "--show-current")); branch != "feature" {
		t.Fatalf("branch = %q, want feature", branch)
	}
}

// TestBranchSwitchCurrentBranchShowsNotice confirms selecting the branch that
// is already checked out does not open the carry/stash prompt.
func TestBranchSwitchCurrentBranchShowsNotice(t *testing.T) {
	dir := newFlowRepo(t, 0)
	writeDirtyBranchFile(t, dir, "dirty.txt")

	m := newFlowModel(t, dir)
	m = drive(t, m, key("b"))
	m = drive(t, m, enter())
	if m.mode != "branches" {
		t.Fatalf("mode = %q, want branches", m.mode)
	}
	if !strings.Contains(m.notice, "Already on feature") {
		t.Fatalf("notice = %q, want already-on message", m.notice)
	}
}

// TestBranchSwitchPromptCancel confirms esc returns to the branch picker.
func TestBranchSwitchPromptCancel(t *testing.T) {
	dir := newFlowRepo(t, 0)
	flowGit(t, dir, "switch", "-q", "main")
	writeDirtyBranchFile(t, dir, "dirty.txt")

	m := newFlowModel(t, dir)
	m = selectBranch(t, m, "feature")
	m = drive(t, m, enter())
	m = drive(t, m, key("esc"))
	if m.mode != "branches" {
		t.Fatalf("after esc, mode = %q, want branches", m.mode)
	}
	if m.pendingBranch != "" {
		t.Fatalf("pendingBranch = %q, want empty", m.pendingBranch)
	}
	if branch := strings.TrimSpace(flowGit(t, dir, "branch", "--show-current")); branch != "main" {
		t.Fatalf("branch = %q, want main", branch)
	}
}

func selectBranch(t *testing.T, m Model, target string) Model {
	t.Helper()
	m = drive(t, m, key("b"))
	if m.mode != "branches" {
		t.Fatalf("after b, mode = %q, want branches (gitOutput=%q)", m.mode, m.gitOutput)
	}
	targetIndex := -1
	for i, branch := range m.branches {
		if branch == target {
			targetIndex = i
			break
		}
	}
	if targetIndex < 0 {
		t.Fatalf("branch %q not found in %#v", target, m.branches)
	}
	for m.branchCursor < targetIndex {
		m = drive(t, m, down())
	}
	for m.branchCursor > targetIndex {
		m = drive(t, m, up())
	}
	return m
}

func writeDirtyBranchFile(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("dirty\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}
