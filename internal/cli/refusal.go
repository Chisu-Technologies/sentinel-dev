package cli

import (
	"errors"
	"fmt"

	"github.com/Chisu-Technologies/sentinel-dev/internal/server"
)

// repositoryNotAdded is the whole answer of a server to a run for a repository
// nobody added to it. It says neither what to do nor where, and it is the first
// answer a new installation gives: only its panel adds a repository.
const repositoryNotAdded = "repo no autorizado para esta org"

// startRefusal turns what the server answered to a new run into what the person
// can do about it. Any other answer is passed on as it is.
func startRefusal(client *server.Client, repository string, err error) error {
	var refused *server.APIError
	if !errors.As(err, &refused) || refused.Detail != repositoryNotAdded {
		return err
	}
	return fmt.Errorf("%s is not added to this Sentinel, and only the repositories added to it receive runs. "+
		"Add it in the panel, under Settings > Repositories (%s/config?tab=repos), and send this again",
		repository, client.Base())
}
