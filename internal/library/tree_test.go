package library

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func plan(t *testing.T, files ...string) Tree {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, files...)
	list, err := ParseFranchises(
		strings.NewReader("# c\n\nBlade Runner: Blade Runner, 2036 Nexus Dawn\n"),
	)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := Sorter{
		Downloads:  dir,
		LinkRoot:   "/media/downloads",
		Franchises: list,
		ThisYear:   2027,
	}.Plan()
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func TestPlan(t *testing.T) {
	tree := plan(
		t,
		"2036.Nexus.Dawn.2017.1080p/flame-2036.mkv",
		"2036.Nexus.Dawn.2017.1080p/Sample/flame-2036-sample[N1C].mkv",
		"2036.Nexus.Dawn.2017.1080p/flame-2036.nfo",
		"Arrival.2016.1080p.mkv",
		"Arrival.2016.2160p.mkv",
		"Heat.1995.1080p/Heat.mkv",
		"Heat.1995.1080p/Subs/English.srt",
		"Pack/Alien.1979.mkv",
		"Pack/Aliens.1986.mkv",
		"Pack/Interview.mkv",
		"Show.S01/Show.S01E01.1080p.mkv",
		"Show.S01/Show.S01E01.1080p.en.srt",
		"show.S02E01.mkv",
		"album/song.flac",
	)
	want := []string{
		"2036 Nexus Dawn (2017)/2036 Nexus Dawn (2017).mkv",
		"2036 Nexus Dawn (2017)/movie.nfo",
		"Alien (1979)/Alien (1979).mkv",
		"Aliens (1986)/Aliens (1986).mkv",
		"Alien (1979)/extras/Interview.mkv",
		"Arrival (2016)/Arrival (2016) - Arrival.2016.2160p.mkv",
		"Arrival (2016)/Arrival (2016).mkv",
		"Heat (1995)/Heat (1995).English.srt",
		"Heat (1995)/Heat (1995).mkv",
		"Show/Season 01/Show S01E01.en.srt",
		"Show/Season 01/Show S01E01.mkv",
		"Show/Season 01/season.nfo",
		"Show/Season 02/Show S02E01.mkv",
		"Show/Season 02/season.nfo",
	}
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(tree)); !slices.Equal(got, want) {
		t.Errorf("tree:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := tree["Heat (1995)/Heat (1995).mkv"].Target; got != "/media/downloads/Heat.1995.1080p/Heat.mkv" {
		t.Errorf("target = %q", got)
	}
	if got := tree["2036 Nexus Dawn (2017)/movie.nfo"].Content; !strings.Contains(
		got,
		"<name>Blade Runner</name>",
	) {
		t.Errorf("movie.nfo = %q", got)
	}
}

func TestPlanNeedsTheDownloads(t *testing.T) {
	if _, err := (Sorter{Downloads: filepath.Join(t.TempDir(), "none")}).Plan(); err == nil {
		t.Error("no error for a missing directory")
	}
}

func TestWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "videos")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := Tree{
		"Old/Season 01/Old.mkv":    {Target: "/x/old"},
		"Old/Season 01/season.nfo": {Content: "o"},
		"Kept/a.mkv":               {Target: "/x/1"},
	}
	tree := Tree{"Kept/a.mkv": {Target: "/x/2"}, "Kept/movie.nfo": {Content: "n"}}
	for _, step := range []Tree{old, tree, tree} {
		if err := step.Write(dir); err != nil {
			t.Fatal(err)
		}
	}
	if target, err := os.Readlink(
		filepath.Join(dir, "Kept/a.mkv"),
	); err != nil ||
		target != "/x/2" {
		t.Errorf("link = %q, %v", target, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Old")); !os.IsNotExist(err) {
		t.Errorf("the old folder is still there: %v", err)
	}
	writeFiles(t, dir, "Kept/real.mkv")
	if err := tree.Write(dir); err == nil {
		t.Error("no error for a file that den did not make")
	}
	if _, err := os.Stat(filepath.Join(dir, "Kept/real.mkv")); err != nil {
		t.Errorf("a real file was removed: %v", err)
	}
}

func TestDigestSeesAFranchiseChange(t *testing.T) {
	tree := plan(t, "Show.S01E01.mkv")
	list := Franchises{{name: "A", prefixes: []string{"show"}}}
	if tree.Digest(nil) == tree.Digest(list) {
		t.Error("the digest must change with the franchises")
	}
}
