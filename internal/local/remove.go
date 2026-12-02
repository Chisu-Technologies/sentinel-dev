package local

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/Chisu-Technologies/sentinel-dev/internal/execx"
)

// What Docker holds for an installation carries one of these labels: compose
// puts the first on its containers, volumes and networks, and the runtime puts
// the second on what it makes beside them for Live View (a network, its
// containers and their package caches).
var removeLabels = []string{
	"com.docker.compose.project=" + Project,
	"sentinel.owner=" + Project,
}

// Removed is what Remove took away.
type Removed struct {
	Containers, Volumes, Networks int
}

// Remove takes the installation off this machine: its containers, volumes and
// networks, what the runtime made beside them, and its folder, secrets
// included. The images stay. It works from Docker's labels, so an installation
// whose folder is gone is still found.
func (i *Install) Remove(ctx context.Context) (Removed, error) {
	if err := i.CheckDocker(ctx); err != nil {
		return Removed{}, err
	}
	var removed Removed
	steps := []struct {
		kind   string
		list   []string
		remove []string
		count  *int
	}{
		// A container goes first and with its anonymous volumes: a volume or
		// a network in use cannot be removed.
		{"containers", []string{"ps", "--all", "--quiet"}, []string{"rm", "--force", "--volumes"}, &removed.Containers},
		{"volumes", []string{"volume", "ls", "--quiet"}, []string{"volume", "rm", "--force"}, &removed.Volumes},
		{"networks", []string{"network", "ls", "--quiet"}, []string{"network", "rm"}, &removed.Networks},
	}
	for _, step := range steps {
		seen := map[string]bool{}
		var ids []string
		for _, label := range removeLabels {
			args := append(append([]string{}, step.list...), "--filter", "label="+label)
			res, err := i.run(ctx, "listing the "+step.kind+" of Sentinel", execx.Command{Name: "docker", Args: args})
			if err != nil {
				return removed, err
			}
			for _, id := range strings.Fields(res.Stdout) {
				if !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
		if len(ids) == 0 {
			continue
		}
		args := append(append([]string{}, step.remove...), ids...)
		if _, err := i.run(ctx, "removing the "+step.kind+" of Sentinel", execx.Command{Name: "docker", Args: args}); err != nil {
			return removed, err
		}
		*step.count = len(ids)
	}
	if err := os.RemoveAll(i.Dir); err != nil {
		return removed, fmt.Errorf("removing %s: %w", i.Dir, err)
	}
	return removed, nil
}
