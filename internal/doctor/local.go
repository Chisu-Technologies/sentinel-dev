package doctor

import (
	"context"
	"fmt"
	"strings"

	"github.com/Chisu-Technologies/sentinel-dev/internal/execx"
	"github.com/Chisu-Technologies/sentinel-dev/internal/local"
)

// Local checks the tools the sentinel client needs on this machine: git to
// package a task, gh for the GitHub sign-in it reuses, ssh to reach a server,
// and Docker, which `sentinel up` runs Sentinel in. A machine that only
// reaches a Sentinel on a server needs no Docker, so its absence is a warning.
func Local(ctx context.Context, runner execx.Runner) Report {
	report := Report{Target: "This machine"}
	report.Checks = append(report.Checks, tool(ctx, runner, "git", "git",
		"Install git: https://git-scm.com/downloads", "--version"))

	gh := tool(ctx, runner, "gh", "GitHub CLI",
		"Install the GitHub CLI: https://cli.github.com", "--version")
	report.Checks = append(report.Checks, gh)
	// Asking gh about its session only makes sense when gh exists.
	if gh.Status == OK {
		report.Checks = append(report.Checks, ghSignIn(ctx, runner))
	}

	report.Checks = append(report.Checks, tool(ctx, runner, "ssh", "ssh",
		"Install an OpenSSH client. On Windows: Settings > System > Optional features > OpenSSH Client.",
		"-V"))

	report.Checks = append(report.Checks, dockerRunning(ctx, runner))
	return report
}

// dockerRunning checks that Docker is installed and answers.
func dockerRunning(ctx context.Context, runner execx.Runner) Check {
	check := Check{ID: "docker", Title: "Docker"}
	const onlyLocal = " A Sentinel on a server does not need it."
	if _, err := runner.LookPath("docker"); err != nil {
		check.Status, check.Detail = Warn, "not installed"
		check.Fix = "Sentinel on this machine needs Docker: https://www.docker.com/products/docker-desktop/." + onlyLocal
		return check
	}
	res, err := runner.Run(ctx, execx.Command{Name: "docker", Args: []string{"info", "--format", "{{.ServerVersion}}"}})
	if err != nil || res.ExitCode != 0 {
		check.Status, check.Detail = Warn, "installed, but it does not answer"
		check.Fix = "Start Docker Desktop, or the Docker service, and run sentinel doctor again." + onlyLocal
		return check
	}
	check.Status, check.Detail = OK, "running"
	if version := firstLine(res.Stdout); version != "" {
		check.Detail = "Docker " + version + " is running"
	}
	return check
}

// Installation checks the Sentinel that `sentinel up` installed on this
// machine, by its containers, which carry the label of its compose project.
// The install guide ends with `sentinel doctor`, and it said "All checks
// passed" without looking at them. The caller asks only where an installation
// exists, so one that is stopped is a warning and one that is half up fails.
func Installation(ctx context.Context, runner execx.Runner) Check {
	check := Check{ID: "sentinel", Title: "Sentinel"}
	res, err := runner.Run(ctx, execx.Command{Name: "docker", Args: []string{
		"ps", "--all", "--filter", "label=com.docker.compose.project=" + local.Project,
		"--format", "{{.Names}}\t{{.State}}\t{{.Status}}"}})
	if err != nil || res.ExitCode != 0 {
		check.Status, check.Detail = Fail, "installed on this machine, but Docker does not answer"
		check.Fix = "Start Docker Desktop, or the Docker service, then run: sentinel up"
		return check
	}
	var total int
	var down, unwell []string
	for _, line := range strings.Split(res.Stdout, "\n") {
		fields := strings.Split(strings.TrimSpace(line), "\t")
		if len(fields) < 2 || fields[0] == "" {
			continue
		}
		total++
		switch {
		case fields[1] != "running":
			down = append(down, fields[0])
		case len(fields) > 2 && (strings.Contains(fields[2], "unhealthy") || strings.Contains(fields[2], "health: starting")):
			unwell = append(unwell, fields[0])
		}
	}
	switch {
	case len(down) == total:
		check.Status, check.Detail, check.Fix = Warn, "installed on this machine, and stopped", "Run: sentinel up"
	case len(down)+len(unwell) > 0:
		check.Status = Fail
		check.Detail = fmt.Sprintf("%d of its %d containers are not running well: %s", len(down)+len(unwell), total, strings.Join(append(down, unwell...), ", "))
		check.Fix = "Run: sentinel up. If it stays like this: docker logs <container>"
	default:
		check.Status, check.Detail = OK, fmt.Sprintf("running on this machine, %d containers", total)
	}
	return check
}

// tool checks that a program is installed and reports its version line.
func tool(ctx context.Context, runner execx.Runner, name, title, fix, versionArg string) Check {
	check := Check{ID: name, Title: title}
	if _, err := runner.LookPath(name); err != nil {
		check.Status, check.Detail, check.Fix = Fail, "not installed", fix
		return check
	}
	check.Status, check.Detail = OK, "installed"
	// The version is a courtesy. A program that is installed but will not
	// print one is still installed.
	if res, err := runner.Run(ctx, execx.Command{Name: name, Args: []string{versionArg}}); err == nil && res.ExitCode == 0 {
		// ssh -V writes to stderr; git and gh write to stdout.
		if line := firstLine(res.Stdout + res.Stderr); line != "" {
			check.Detail = line
		}
	}
	return check
}

// ghSignIn checks that gh holds a session for github.com. It reads only the
// exit status: the output of that command names accounts and token scopes,
// and none of that belongs in a report.
func ghSignIn(ctx context.Context, runner execx.Runner) Check {
	check := Check{ID: "gh-sign-in", Title: "GitHub sign-in"}
	res, err := runner.Run(ctx, execx.Command{Name: "gh", Args: []string{"auth", "status", "--hostname", "github.com"}})
	if err != nil || res.ExitCode != 0 {
		check.Status, check.Detail, check.Fix = Fail, "gh is not signed in to github.com", "Run: gh auth login"
		return check
	}
	check.Status, check.Detail = OK, "signed in to github.com"
	return check
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}
