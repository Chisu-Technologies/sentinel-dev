package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// credentials is what `sentinel login` keeps: one server and its API key. The
// environment wins over it, so SENTINEL_URL and SENTINEL_API_KEY still work
// as before for CI and scripts.
type credentials struct {
	URL    string `json:"url"`
	APIKey string `json:"api_key"`
}

var errNoConfigDir = errors.New("this user has no configuration folder to keep a sign-in in")

// signInDir is the folder the sign-ins are kept in: on Linux ~/.config/sentinel
// and on macOS ~/Library/Application Support/sentinel.
//
// On Windows it is .sentinel in the home folder, beside the installation `up`
// keeps there, and not %AppData%. A desktop app installed from the Microsoft
// Store, the Claude app among them, gives every process it starts a private
// copy of %AppData%: a sign-in an agent made from that app was written there,
// and the person's own terminal found none.
func signInDir(env Env) (string, error) {
	if env.Build.OS == "windows" && env.HomeDir != "" {
		return filepath.Join(env.HomeDir, ".sentinel"), nil
	}
	return formerSignInDir(env)
}

// formerSignInDir is where every sign-in was kept before, the user's
// configuration folder. It is still read, so an update signs nobody out.
func formerSignInDir(env Env) (string, error) {
	if env.ConfigDir == "" {
		return "", errNoConfigDir
	}
	return filepath.Join(env.ConfigDir, "sentinel"), nil
}

// signInFile is where the file name is written, and where a sign-in older than
// that place may still be: empty when it is the same file or there is none.
func signInFile(env Env, name string) (path, former string, err error) {
	dir, err := signInDir(env)
	if err != nil {
		return "", "", err
	}
	path = filepath.Join(dir, name)
	if old, err := formerSignInDir(env); err == nil && filepath.Join(old, name) != path {
		former = filepath.Join(old, name)
	}
	return path, former, nil
}

// readSignInFile reads the file from its place, or from the former one when it
// is not there yet. path is always the place it is written to.
func readSignInFile(env Env, name string) (data []byte, path string, err error) {
	path, former, err := signInFile(env, name)
	if err != nil {
		return nil, "", err
	}
	data, err = os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) && former != "" {
		data, err = os.ReadFile(former)
	}
	return data, path, err
}

// credentialsPath is where `login` writes the sign-in.
func credentialsPath(env Env) (string, error) {
	path, _, err := signInFile(env, "credentials.json")
	return path, err
}

// loadCredentials returns the saved sign-in, or ok=false when there is none.
func loadCredentials(env Env) (creds credentials, ok bool, err error) {
	data, path, err := readSignInFile(env, "credentials.json")
	if errors.Is(err, errNoConfigDir) || errors.Is(err, fs.ErrNotExist) {
		return credentials{}, false, nil
	}
	if err != nil {
		return credentials{}, false, err
	}
	if json.Unmarshal(data, &creds) != nil || creds.URL == "" || creds.APIKey == "" {
		return credentials{}, false, fmt.Errorf("%s is not a sign-in this command wrote; remove it and run sentinel login", path)
	}
	return creds, true, nil
}

// saveCredentials writes the sign-in readable by this user only. It is written
// beside its place and renamed, so an interrupted write never leaves half a key.
func saveCredentials(env Env, creds credentials) (string, error) {
	path, err := credentialsPath(env)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".credentials-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		tmp.Close()
		return "", err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	return path, os.Rename(tmp.Name(), path)
}

// removeCredentials deletes the saved sign-in, the one in the former place
// too; ok=false when there was none. path is the file that was removed, so
// what `logout` prints is where the sign-in was.
func removeCredentials(env Env) (path string, ok bool, err error) {
	path, former, err := signInFile(env, "credentials.json")
	if err != nil {
		return "", false, err
	}
	removed := ""
	for _, file := range []string{path, former} {
		if file == "" {
			continue
		}
		switch err := os.Remove(file); {
		case err == nil:
			if removed == "" {
				removed = file
			}
		case !errors.Is(err, fs.ErrNotExist):
			return file, removed != "", err
		}
	}
	if removed == "" {
		return path, false, nil
	}
	return removed, true, nil
}
