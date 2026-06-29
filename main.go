package main

import (
	"bufio"
	"crypto/md5"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	// Handle --help flag
	for _, arg := range os.Args[1:] {
		if arg == "--help" || arg == "-h" {
			fmt.Println(`wt — create a temporary git worktree and spawn a shell in it

Usage:
  wt [--help|-h]

The tool:
  1. Creates a new git worktree on a branch named worktree/<hash>
  2. Copies files/directories listed in .worktreeinclude from the root
     of the main repo into the worktree
  3. Spawns $SHELL inside the worktree
  4. On shell exit, removes the worktree

If already inside a worktree, it copies .worktreeinclude entries
to the current worktree root and exits immediately.`)
			return
		}
	}

	// Find git root
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "not a git repository")
		os.Exit(1)
	}
	gitRoot := filepath.Clean(string(out[:len(out)-1]))

	// Check if already inside a worktree
	gitDirOut, err := exec.Command("git", "rev-parse", "--git-dir").Output()
	if err == nil {
		gitDir := filepath.Clean(string(gitDirOut[:len(gitDirOut)-1]))
		if strings.Contains(gitDir, "worktrees") {
			// Already in a worktree — just copy .worktreeinclude and exit
			includeFile := filepath.Join(gitRoot, ".worktreeinclude")
			if err := copyIncluded(gitRoot, gitRoot, includeFile); err != nil {
				fmt.Fprintf(os.Stderr, "warning: %v\n", err)
			}
			return
		}
	}

	// Generate short hash from timestamp
	ts := fmt.Sprintf("%d", time.Now().UnixNano())
	hash := fmt.Sprintf("%x", md5.Sum([]byte(ts)))[:8]

	worktreeDir := filepath.Join(gitRoot, ".claude", "worktrees", hash)

	// Create the worktree
	cmd := exec.Command("git", "worktree", "add", "-b", "worktree/"+hash, worktreeDir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "failed to create worktree: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("worktree created: %s\n", worktreeDir)

	// Copy entries listed in .worktreeinclude
	includeFile := filepath.Join(gitRoot, ".worktreeinclude")
	if err := copyIncluded(gitRoot, worktreeDir, includeFile); err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}

	if err := os.Chdir(worktreeDir); err != nil {
		fmt.Fprintf(os.Stderr, "failed to chdir: %v\n", err)
		os.Exit(1)
	}

	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	shellCmd := exec.Command(shell)
	shellCmd.Stdin = os.Stdin
	shellCmd.Stdout = os.Stdout
	shellCmd.Stderr = os.Stderr
	shellCmd.Env = append(os.Environ(), "PWD="+worktreeDir, "WORKTREE="+hash)
	shellCmd.Run()

	fmt.Printf("cleaning up worktree %s...\n", hash)
	clean := exec.Command("git", "-C", gitRoot, "worktree", "remove", "--force", worktreeDir)
	clean.Stdout = os.Stdout
	clean.Stderr = os.Stderr
	if err := clean.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "failed to remove worktree: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("done.")
}

func copyIncluded(srcRoot, dstRoot, includeFile string) error {
	f, err := os.Open(includeFile)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open .worktreeinclude: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		src := filepath.Join(srcRoot, filepath.FromSlash(line))
		dst := filepath.Join(dstRoot, filepath.FromSlash(line))
		if err := copyPath(src, dst); err != nil {
			fmt.Fprintf(os.Stderr, "warning: copy %s: %v\n", line, err)
		} else {
			fmt.Printf("copied: %s\n", line)
		}
	}
	return scanner.Err()
}

// copyPath copies src to dst, preserving symlinks and recursing into directories.
func copyPath(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	switch {
	case info.Mode()&os.ModeSymlink != 0:
		return copySymlink(src, dst)
	case info.IsDir():
		return copyDir(src, dst)
	default:
		return copyFile(src, dst, info.Mode())
	}
}

func copySymlink(src, dst string) error {
	target, err := os.Readlink(src)
	if err != nil {
		return err
	}
	// Resolve relative symlinks to absolute so they remain valid in the worktree
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(src), target)
	}
	os.Remove(dst) // remove if exists
	return os.Symlink(target, dst)
}

func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := copyPath(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
