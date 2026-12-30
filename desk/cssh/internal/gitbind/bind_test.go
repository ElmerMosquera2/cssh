package gitbind

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ElmerMosquera2/cssh/desk/cssh/internal/profile"
)

func initTestRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	cmd := exec.Command("git", "-C", dir, "init")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init failed: %s (%v)", string(out), err)
	}
}

func gitLocalConfig(t *testing.T, dir, key string) (string, error) {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "config", "--local", "--get", key).Output()
	return strings.TrimSpace(string(out)), err
}

func TestBuildSSHCommand(t *testing.T) {
	got := BuildSSHCommand("/home/user/.ssh/id_ed25519_pers")
	want := "ssh -i '/home/user/.ssh/id_ed25519_pers' -o IdentitiesOnly=yes"
	if got != want {
		t.Errorf("BuildSSHCommand() = %q, want %q", got, want)
	}

	gotQuoted := BuildSSHCommand("/tmp/my 'key' path/id_ed25519")
	wantQuoted := "ssh -i '/tmp/my '\\''key'\\'' path/id_ed25519' -o IdentitiesOnly=yes"
	if gotQuoted != wantQuoted {
		t.Errorf("BuildSSHCommand(quoted) = %q, want %q", gotQuoted, wantQuoted)
	}
}

func TestAdoptOnDisk(t *testing.T) {
	tmpDir := t.TempDir()
	repoDir := filepath.Join(tmpDir, "mi-repo")
	initTestRepo(t, repoDir)

	key1 := filepath.Join(tmpDir, "id_ed25519_personal")
	if err := os.WriteFile(key1, []byte("fake-key-1"), 0600); err != nil {
		t.Fatalf("write key1: %v", err)
	}
	key2 := filepath.Join(tmpDir, "id_ed25519_empresa")
	if err := os.WriteFile(key2, []byte("fake-key-2"), 0600); err != nil {
		t.Fatalf("write key2: %v", err)
	}

	// 1. Adoptar repositorio con perfil completo
	buf := new(bytes.Buffer)
	err := Adopt(AdoptOptions{
		Profile: profile.Profile{
			Name:    "personal",
			Key:     key1,
			GitName: "Elmer Personal",
			Email:   "elmer@personal.dev",
		},
		RepoDir: repoDir,
		Stdout:  buf,
	})
	if err != nil {
		t.Fatalf("Adopt error: %v", err)
	}

	if !strings.Contains(buf.String(), `adoptado con el perfil "personal"`) {
		t.Errorf("expected success output, got: %s", buf.String())
	}

	gotSSH, err := gitLocalConfig(t, repoDir, "core.sshCommand")
	if err != nil || gotSSH != BuildSSHCommand(key1) {
		t.Errorf("core.sshCommand = %q (err=%v), want %q", gotSSH, err, BuildSSHCommand(key1))
	}
	gotName, err := gitLocalConfig(t, repoDir, "user.name")
	if err != nil || gotName != "Elmer Personal" {
		t.Errorf("user.name = %q (err=%v), want %q", gotName, err, "Elmer Personal")
	}
	gotEmail, err := gitLocalConfig(t, repoDir, "user.email")
	if err != nil || gotEmail != "elmer@personal.dev" {
		t.Errorf("user.email = %q (err=%v), want %q", gotEmail, err, "elmer@personal.dev")
	}

	// 2. Adoptar desde un subdirectorio cambiando a otro perfil
	subDir := filepath.Join(repoDir, "src", "pkg")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("mkdir subdir: %v", err)
	}

	buf.Reset()
	err = Adopt(AdoptOptions{
		Profile: profile.Profile{
			Name:    "empresa",
			Key:     key2,
			GitName: "Elmer Work",
			Email:   "elmer@empresa.com",
		},
		RepoDir: subDir,
		Stdout:  buf,
	})
	if err != nil {
		t.Fatalf("Adopt from subdir error: %v", err)
	}

	gotSSH, _ = gitLocalConfig(t, repoDir, "core.sshCommand")
	if gotSSH != BuildSSHCommand(key2) {
		t.Errorf("updated core.sshCommand = %q, want %q", gotSSH, BuildSSHCommand(key2))
	}
	gotName, _ = gitLocalConfig(t, repoDir, "user.name")
	if gotName != "Elmer Work" {
		t.Errorf("updated user.name = %q, want %q", gotName, "Elmer Work")
	}
	gotEmail, _ = gitLocalConfig(t, repoDir, "user.email")
	if gotEmail != "elmer@empresa.com" {
		t.Errorf("updated user.email = %q, want %q", gotEmail, "elmer@empresa.com")
	}
}

func TestAdoptSSHOnlyProfileAndHTTPSWarning(t *testing.T) {
	tmpDir := t.TempDir()
	repoDir := filepath.Join(tmpDir, "https-repo")
	initTestRepo(t, repoDir)

	if err := exec.Command("git", "-C", repoDir, "remote", "add", "origin", "https://github.com/org/repo.git").Run(); err != nil {
		t.Fatalf("git remote add failed: %v", err)
	}

	keyPath := filepath.Join(tmpDir, "id_vps")
	if err := os.WriteFile(keyPath, []byte("fake-key"), 0600); err != nil {
		t.Fatalf("write key: %v", err)
	}

	buf := new(bytes.Buffer)
	err := Adopt(AdoptOptions{
		Profile: profile.Profile{
			Name: "vps",
			Key:  keyPath,
		},
		RepoDir: repoDir,
		Stdout:  buf,
	})
	if err != nil {
		t.Fatalf("Adopt error: %v", err)
	}

	if !strings.Contains(buf.String(), "Advertencia: el remoto 'origin' usa HTTP/HTTPS") {
		t.Errorf("expected HTTPS remote warning, got: %s", buf.String())
	}

	gotSSH, err := gitLocalConfig(t, repoDir, "core.sshCommand")
	if err != nil || gotSSH != BuildSSHCommand(keyPath) {
		t.Errorf("core.sshCommand = %q (err=%v), want %q", gotSSH, err, BuildSSHCommand(keyPath))
	}
	if _, err := gitLocalConfig(t, repoDir, "user.name"); err == nil {
		t.Errorf("expected user.name not to be set for SSH-only profile")
	}
	if _, err := gitLocalConfig(t, repoDir, "user.email"); err == nil {
		t.Errorf("expected user.email not to be set for SSH-only profile")
	}
}

func TestAdoptDryRun(t *testing.T) {
	tmpDir := t.TempDir()
	repoDir := filepath.Join(tmpDir, "dry-repo")
	initTestRepo(t, repoDir)

	buf := new(bytes.Buffer)
	err := Adopt(AdoptOptions{
		Profile: profile.Profile{
			Name:    "pers",
			Key:     filepath.Join(tmpDir, "nonexistent_key"),
			GitName: "Pers Name",
			Email:   "pers@mail.com",
		},
		RepoDir: repoDir,
		DryRun:  true,
		Stdout:  buf,
	})
	if err != nil {
		t.Fatalf("Adopt dry-run error: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "[dry-run] Perfil resuelto: pers") {
		t.Errorf("expected dry-run profile header, got: %s", out)
	}
	if !strings.Contains(out, "config --local core.sshCommand") {
		t.Errorf("expected core.sshCommand in dry-run, got: %s", out)
	}
	if !strings.Contains(out, `config --local user.name "Pers Name"`) {
		t.Errorf("expected user.name in dry-run, got: %s", out)
	}
	if !strings.Contains(out, `config --local user.email "pers@mail.com"`) {
		t.Errorf("expected user.email in dry-run, got: %s", out)
	}

	// Verificar que no modificó .git/config
	if _, err := gitLocalConfig(t, repoDir, "core.sshCommand"); err == nil {
		t.Errorf("dry-run should not write core.sshCommand to .git/config")
	}
}

func TestAdoptErrors(t *testing.T) {
	tmpDir := t.TempDir()
	nonGitDir := filepath.Join(tmpDir, "not-a-repo")
	if err := os.MkdirAll(nonGitDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	keyPath := filepath.Join(tmpDir, "id_key")
	_ = os.WriteFile(keyPath, []byte("fake"), 0600)

	// 1. Directorio que no es repo Git
	err := Adopt(AdoptOptions{
		Profile: profile.Profile{Name: "p", Key: keyPath},
		RepoDir: nonGitDir,
	})
	if err == nil || !strings.Contains(err.Error(), "no es un repositorio Git válido") {
		t.Errorf("expected non-git repo error, got: %v", err)
	}

	// 2. Directorio inexistente
	err = Adopt(AdoptOptions{
		Profile: profile.Profile{Name: "p", Key: keyPath},
		RepoDir: filepath.Join(tmpDir, "missing"),
	})
	if err == nil {
		t.Errorf("expected error for missing directory, got nil")
	}

	// 3. Clave SSH ausente en disco
	repoDir := filepath.Join(tmpDir, "valid-repo")
	initTestRepo(t, repoDir)
	err = Adopt(AdoptOptions{
		Profile: profile.Profile{Name: "p", Key: filepath.Join(tmpDir, "missing_key")},
		RepoDir: repoDir,
	})
	if err == nil || !strings.Contains(err.Error(), "no se puede acceder a la clave SSH") {
		t.Errorf("expected missing SSH key error, got: %v", err)
	}

	// 4. Clave SSH apunta a un directorio
	err = Adopt(AdoptOptions{
		Profile: profile.Profile{Name: "p", Key: nonGitDir},
		RepoDir: repoDir,
	})
	if err == nil || !strings.Contains(err.Error(), "no corresponde a un archivo regular") {
		t.Errorf("expected directory key error, got: %v", err)
	}
}
