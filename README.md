# wt

A CLI tool that creates a temporary Git worktree, drops you into a shell inside it, and cleans up automatically when you exit.

## What it does

1. Creates a new branch `worktree/<hash>` and checks it out under `.claude/worktrees/<hash>`
2. Copies any files listed in `.worktreeinclude` from the repo root into the worktree
3. Spawns a new shell inside the worktree directory
4. When you exit the shell, removes the worktree automatically

## Build

```bash
./build.sh
```

This produces a `wt` binary.

## Usage

Run `wt` from anywhere inside a Git repository:

```bash
wt
```

## .worktreeinclude

Optional file at the repo root. List paths (one per line) to copy into each new worktree:

```
.env
config/local.yaml
```

Lines starting with `#` and blank lines are ignored.
