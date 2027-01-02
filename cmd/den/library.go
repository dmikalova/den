package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/dmikalova/den/v3/internal/library"
)

// libraryTimeout is longer than the first scan, which downloads all posters.
const libraryTimeout = 20 * time.Minute

// libraryHost sorts the downloads for Jellyfin. It runs on den, from a timer
// of the login user, and asks Jellyfin for nothing if no download and no franchise changed.
func libraryHost(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("den library", flag.ContinueOnError)
	flags.SetOutput(stderr)
	downloads := flags.String(
		"downloads",
		"/mnt/storage/rtorrent/complete",
		"directory of the completed downloads",
	)
	linkRoot := flags.String(
		"link-root",
		"/media/downloads",
		"the path of -downloads in the Jellyfin container",
	)
	dir := flags.String(
		"dir",
		"/srv/cache/jellyfin-library",
		"directory for the links and the state",
	)
	list := flags.String("franchises", "", "file with the franchises")
	server := flags.String("url", "http://127.0.0.1:8096", "address of Jellyfin")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("den library: %w", errUsage)
	}

	franchises, err := readFranchises(*list)
	if err != nil {
		return err
	}
	tree, err := library.Sorter{
		Downloads:  *downloads,
		LinkRoot:   *linkRoot,
		Franchises: franchises,
		ThisYear:   time.Now().Year(),
	}.Plan()
	if err != nil {
		return err
	}
	if err := tree.Write(filepath.Join(*dir, "videos")); err != nil {
		return err
	}

	stateFile := filepath.Join(*dir, "grouped")
	state, err := os.ReadFile(stateFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read the library state: %w", err)
	}
	digest := tree.Digest(franchises)
	if string(bytes.TrimSpace(state)) == digest {
		return nil
	}
	if err := group(ctx, *server, franchises, stdout); err != nil {
		return err
	}
	if err := os.WriteFile(stateFile, []byte(digest+"\n"), 0o644); err != nil {
		return fmt.Errorf("write the library state: %w", err)
	}
	return nil
}

func readFranchises(name string) (library.Franchises, error) {
	if name == "" {
		return nil, nil
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open the franchises: %w", err)
	}
	defer func() { _ = f.Close() }()
	return library.ParseFranchises(f)
}

func group(
	ctx context.Context,
	server string,
	franchises library.Franchises,
	log io.Writer,
) (err error) {
	name, password := os.Getenv("JELLYFIN_USERNAME"), os.Getenv("JELLYFIN_PASSWORD")
	if name == "" || password == "" {
		return errors.New("den library needs JELLYFIN_USERNAME and JELLYFIN_PASSWORD")
	}
	ctx, cancel := context.WithTimeout(ctx, libraryTimeout)
	defer cancel()
	j := &library.Jellyfin{URL: server, HTTP: &http.Client{Timeout: 2 * time.Minute}}
	if err := j.Login(ctx, name, password); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, j.Logout(ctx)) }()
	return j.Group(ctx, franchises, log)
}
