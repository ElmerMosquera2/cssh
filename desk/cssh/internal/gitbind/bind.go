package gitbind

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ElmerMosquera2/cssh/desk/cssh/internal/profile"
)

// AdoptOptions configures adopting an existing Git repository to a profile.
type AdoptOptions struct {
	Profile profile.Profile
	RepoDir string
	DryRun  bool
	Stdout  io.Writer
	Stderr  io.Writer
}

// ShellQuote protects a value from shell interpretation using single quotes.
func ShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

// BuildSSHCommand constructs a cross-platform SSH command compatible with Git's shell.
func BuildSSHCommand(absKey string) string {
	key := filepath.ToSlash(absKey)
	return fmt.Sprintf("ssh -i %s -o IdentitiesOnly=yes", ShellQuote(key))
}

// ValidateKeyFile verifies that the SSH key exists on disk and is a regular file.
func ValidateKeyFile(absKey string) error {
	keyInfo, err := os.Stat(absKey)
	if err != nil {
		return fmt.Errorf("no se puede acceder a la clave SSH %q: %w", absKey, err)
	}
	if !keyInfo.Mode().IsRegular() {
		return fmt.Errorf("la ruta de la clave SSH no corresponde a un archivo regular: %q", absKey)
	}
	return nil
}

// ResolveGitRepo verifies that dir is inside a valid Git repository and returns
// the repository root path (or the cleaned absolute path for bare repositories).
func ResolveGitRepo(dir string) (string, error) {
	target := strings.TrimSpace(dir)
	if target == "" {
		target = "."
	}

	fi, err := os.Stat(target)
	if err != nil {
		return "", fmt.Errorf("no se puede acceder al directorio %q: %w", target, err)
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("la ruta %q no es un directorio", target)
	}

	checkCmd := exec.Command("git", "-C", target, "rev-parse", "--git-dir")
	if _, err := checkCmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("el directorio %q no es un repositorio Git válido", target)
	}

	topCmd := exec.Command("git", "-C", target, "rev-parse", "--show-toplevel")
	if out, err := topCmd.Output(); err == nil {
		if root := strings.TrimSpace(string(out)); root != "" {
			return filepath.Clean(root), nil
		}
	}

	absDir, err := filepath.Abs(target)
	if err != nil {
		return filepath.Clean(target), nil
	}
	return absDir, nil
}

// ApplyConfig writes core.sshCommand and optional user.name/user.email into
// the repository's local .git/config.
func ApplyConfig(repoDir string, p profile.Profile, sshCmd string) error {
	if err := setLocalGitConfig(repoDir, "core.sshCommand", sshCmd); err != nil {
		return err
	}
	if p.GitName != "" {
		if err := setLocalGitConfig(repoDir, "user.name", p.GitName); err != nil {
			return err
		}
	}
	if p.Email != "" {
		if err := setLocalGitConfig(repoDir, "user.email", p.Email); err != nil {
			return err
		}
	}
	return nil
}

func setLocalGitConfig(repoDir, key, value string) error {
	cmd := exec.Command("git", "-C", repoDir, "config", "--local", key, value)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("configurar %s: %s (%w)", key, strings.TrimSpace(string(out)), err)
	}
	return nil
}

func getOriginRemoteURL(repoDir string) string {
	cmd := exec.Command("git", "-C", repoDir, "remote", "get-url", "origin")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Adopt binds an existing Git repository to an existing CSSH profile.
func Adopt(opts AdoptOptions) error {
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}

	repoRoot, err := ResolveGitRepo(opts.RepoDir)
	if err != nil {
		return err
	}

	absKey, err := profile.ExpandHome(opts.Profile.Key)
	if err != nil {
		return fmt.Errorf("expandir ruta de clave SSH: %w", err)
	}

	sshCmd := BuildSSHCommand(absKey)

	if opts.DryRun {
		fmt.Fprintf(opts.Stdout, "[dry-run] Perfil resuelto: %s\n", opts.Profile.Name)
		fmt.Fprintf(opts.Stdout, "[dry-run] Clave SSH:       %s (%s)\n", opts.Profile.Key, absKey)
		fmt.Fprintf(opts.Stdout, "[dry-run] Repositorio:     %s\n", repoRoot)

		step := 1
		fmt.Fprintf(opts.Stdout, "[dry-run] %d. git -C %q config --local core.sshCommand %q\n", step, repoRoot, sshCmd)
		if opts.Profile.GitName != "" {
			step++
			fmt.Fprintf(opts.Stdout, "[dry-run] %d. git -C %q config --local user.name %q\n", step, repoRoot, opts.Profile.GitName)
		}
		if opts.Profile.Email != "" {
			step++
			fmt.Fprintf(opts.Stdout, "[dry-run] %d. git -C %q config --local user.email %q\n", step, repoRoot, opts.Profile.Email)
		}
		return nil
	}

	if err := ValidateKeyFile(absKey); err != nil {
		return err
	}

	if err := ApplyConfig(repoRoot, opts.Profile, sshCmd); err != nil {
		return err
	}

	fmt.Fprintf(opts.Stdout, "✓ Repositorio %q adoptado con el perfil %q.\n", repoRoot, opts.Profile.Name)
	fmt.Fprintf(opts.Stdout, "  core.sshCommand = %q\n", sshCmd)
	if opts.Profile.GitName != "" {
		fmt.Fprintf(opts.Stdout, "  user.name       = %q\n", opts.Profile.GitName)
	}
	if opts.Profile.Email != "" {
		fmt.Fprintf(opts.Stdout, "  user.email      = %q\n", opts.Profile.Email)
	}

	if originURL := getOriginRemoteURL(repoRoot); strings.HasPrefix(originURL, "http://") || strings.HasPrefix(originURL, "https://") {
		fmt.Fprintf(opts.Stdout, "Advertencia: el remoto 'origin' usa HTTP/HTTPS (%s). core.sshCommand solo aplica a remotos SSH.\n", originURL)
	}

	return nil
}
