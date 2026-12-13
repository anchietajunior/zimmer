package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/anchietajunior/zimmer/internal/config"
)

func newRepository(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "shop")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.email=test@example.com", "-c", "user.name=Test", "commit", "-q", "--allow-empty", "-m", "first"},
	} {
		command := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, output)
		}
	}
	return dir
}

func TestAddLoadAndRemoveProject(t *testing.T) {
	home := config.Home{Dir: t.TempDir()}
	repository := newRepository(t)

	added, err := Add(home, repository, "")
	if err != nil {
		t.Fatal(err)
	}
	if added.Name != "shop" {
		t.Fatalf("name = %q, want shop", added.Name)
	}
	if _, err := Add(home, repository, ""); err == nil {
		t.Fatal("adding the same project twice should fail")
	}
	projects, err := List(home)
	if err != nil || len(projects) != 1 || resolvePath(projects[0].Path) != resolvePath(repository) {
		t.Fatalf("list = %+v, %v", projects, err)
	}
	if err := Remove(home, "shop"); err != nil {
		t.Fatal(err)
	}
	if projects, _ := List(home); len(projects) != 0 {
		t.Fatalf("project still listed after remove: %+v", projects)
	}
}

func TestAddRejectsFolderWithoutGit(t *testing.T) {
	home := config.Home{Dir: t.TempDir()}
	if _, err := Add(home, t.TempDir(), "plain"); err == nil {
		t.Fatal("expected an error for a folder that is not a git repository")
	}
}

func TestNewWorkspaceCreatesWorktreeAndCopiesFiles(t *testing.T) {
	home := config.Home{Dir: t.TempDir()}
	repository := newRepository(t)
	if err := os.WriteFile(filepath.Join(repository, ".env"), []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	project, err := Add(home, repository, "")
	if err != nil {
		t.Fatal(err)
	}
	project.Copy = []string{".env", ".env.local"}

	workspace, report, err := project.NewWorkspace("feat-login", "")
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"copied .env", "not found .env.local"}; !slices.Equal(report, want) {
		t.Fatalf("report = %v, want %v", report, want)
	}
	copied, err := os.ReadFile(filepath.Join(workspace.Path, ".env"))
	if err != nil || string(copied) != "SECRET=1\n" {
		t.Fatalf(".env in workspace = %q, %v", copied, err)
	}
	workspaces, err := project.Workspaces()
	if err != nil || len(workspaces) != 2 || workspaces[0].Name != MainWorkspace || workspaces[1].Name != "feat-login" || workspaces[1].Branch != "feat-login" {
		t.Fatalf("workspaces = %+v, %v", workspaces, err)
	}
	if got := project.UniqueWorkspaceName("feat-login"); got != "feat-login-2" {
		t.Fatalf("unique name = %q, want feat-login-2", got)
	}

	foundProject, foundWorkspace, err := FindByDir(home, filepath.Join(workspace.Path))
	if err != nil || foundProject.Name != "shop" || foundWorkspace.Name != "feat-login" {
		t.Fatalf("FindByDir = %s/%s, %v", foundProject.Name, foundWorkspace.Name, err)
	}
	_, mainWorkspace, err := FindByDir(home, repository)
	if err != nil || mainWorkspace.Name != MainWorkspace {
		t.Fatalf("FindByDir on project folder = %s, %v", mainWorkspace.Name, err)
	}

	if err := project.RemoveWorkspace("feat-login", false); err == nil {
		t.Fatal("git should refuse to remove a worktree with an untracked .env")
	}
	if err := project.RemoveWorkspace("feat-login", true); err != nil {
		t.Fatalf("forced remove: %v", err)
	}
	if err := project.RemoveWorkspace(MainWorkspace, true); err == nil {
		t.Fatal("removing main should fail")
	}
}
