package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// runUninstall takes Sentinel off this machine. There was no way to: on
// 2026-12-02 a reinstall needed ten containers, ten volumes, five networks,
// the installation folder and the sign-in removed by hand.
func runUninstall(ctx context.Context, args []string, env Env) int {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "remove Sentinel and its data without asking again")
	dir := fs.String("dir", "", "the folder the installation keeps its files in")
	if code := parse(fs, args, env, "uninstall --yes [--dir <folder>]"); code >= 0 {
		return code
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(env.Stderr, "sentinel uninstall takes no arguments, only flags")
		return ExitUsage
	}
	if *dir == "" {
		d, err := localDir(env)
		if err != nil {
			fmt.Fprintf(env.Stderr, "sentinel uninstall: %v\n", err)
			return ExitFailed
		}
		*dir = d
	}
	// What goes cannot come back, so the flag is the confirmation.
	if !*yes {
		fmt.Fprintf(env.Stderr, "sentinel uninstall removes Sentinel from this machine: its containers, its data (runs, repositories, settings) and its secrets, in Docker and in %s, and the sign-in of this command. It cannot be undone.\n", *dir)
		fmt.Fprintln(env.Stderr, "To keep a copy of the data first: sentinel backup. To go ahead: sentinel uninstall --yes")
		return ExitUsage
	}

	removed, err := newInstall(env, *dir).Remove(ctx)
	if err != nil {
		fmt.Fprintf(env.Stderr, "sentinel uninstall: %v\n", err)
		return ExitFailed
	}
	signIns, err := removeSignIns(env)
	if err != nil {
		fmt.Fprintf(env.Stderr, "sentinel uninstall: %v\n", err)
		return ExitFailed
	}

	fmt.Fprintf(env.Stdout, "Removed Sentinel from this machine: %d containers, %d volumes and %d networks in Docker, and %s.\n",
		removed.Containers, removed.Volumes, removed.Networks, *dir)
	if signIns > 0 {
		fmt.Fprintln(env.Stdout, "The sign-in of this command is removed too. Its key goes on working on a server until you revoke it there, in Settings > API keys.")
	}
	exe := env.Executable
	if exe == "" {
		exe = "sentinel"
	}
	fmt.Fprintln(env.Stdout, "\nWhat stays, for you to remove if you want:")
	fmt.Fprintln(env.Stdout, "  - Sentinel's images in Docker. Docker Desktop's Images page, or docker image rm, removes them.")
	fmt.Fprintf(env.Stdout, "  - This command: %s. Delete it, and its folder from your PATH if the installer added it.\n", exe)
	fmt.Fprintln(env.Stdout, "  - The Claude Code plugin: claude plugin uninstall sentinel@chisu-sentinel")
	fmt.Fprintln(env.Stdout, "  - What sentinel agents added to your coding agents, with the copy of each file it kept next to it (*.before-sentinel).")
	return ExitOK
}

// removeSignIns removes what `login` and `login --chatgpt` kept, in their
// place and in the one they had before, and the folder they leave empty. It
// counts the files it removed.
func removeSignIns(env Env) (int, error) {
	count := 0
	for _, name := range []string{"credentials.json", "chatgpt.json"} {
		path, former, err := signInFile(env, name)
		if errors.Is(err, errNoConfigDir) {
			return count, nil
		}
		if err != nil {
			return count, err
		}
		for _, file := range []string{path, former} {
			if file == "" {
				continue
			}
			switch err := os.Remove(file); {
			case err == nil:
				count++
			case !errors.Is(err, fs.ErrNotExist):
				return count, err
			}
			// Gone only when empty: the installation may live there too.
			_ = os.Remove(filepath.Dir(file))
		}
	}
	return count, nil
}
