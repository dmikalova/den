package library

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// maxSample is larger than any sample clip and smaller than a real video.
const maxSample = 300 << 20

var sampleName = regexp.MustCompile(`(?i)(?:^|[^a-z])sample(?:[^a-z]|$)`)

var videoExts = []string{".mkv", ".mp4", ".m4v", ".avi", ".mov", ".ts", ".m2ts", ".webm", ".wmv"}

var subtitleExts = []string{".srt", ".ass", ".ssa", ".sub", ".idx", ".sup", ".vtt"}

// Tree is the wanted content of the library directory, by relative path.
type Tree map[string]Entry

// Entry is a link to a download, or a small metadata file.
type Entry struct {
	Target  string
	Content string
}

// Sorter turns downloads into a Tree.
type Sorter struct {
	// Downloads is the directory to read.
	Downloads string
	// LinkRoot is where Jellyfin sees Downloads. The links point there.
	LinkRoot   string
	Franchises Franchises
	ThisYear   int
}

type download struct {
	rel  string
	size int64
}

func (d download) stem() string {
	return strings.TrimSuffix(path.Base(d.rel), path.Ext(d.rel))
}

func hasExt(name string, exts []string) bool {
	return slices.Contains(exts, strings.ToLower(path.Ext(name)))
}

// Plan reads the downloads and returns the tree they belong in.
func (s Sorter) Plan() (Tree, error) {
	entries, err := os.ReadDir(s.Downloads)
	if err != nil {
		return nil, fmt.Errorf("read the downloads: %w", err)
	}
	tree := Tree{}
	shows := map[string]string{}
	for _, e := range entries {
		videos, subtitles, err := s.scan(e.Name())
		if err != nil {
			return nil, err
		}
		s.place(tree, shows, e, videos, subtitles)
	}
	return tree, nil
}

func (s Sorter) scan(top string) (videos, subtitles []download, err error) {
	err = filepath.WalkDir(
		filepath.Join(s.Downloads, top),
		func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(s.Downloads, p)
			if err != nil {
				return err
			}
			file := download{rel: filepath.ToSlash(rel), size: info.Size()}
			switch {
			case hasExt(rel, subtitleExts):
				subtitles = append(subtitles, file)
			case hasExt(rel, videoExts) && (file.size > maxSample || !sampleName.MatchString(file.rel)):
				videos = append(videos, file)
			}
			return nil
		},
	)
	if err != nil {
		return nil, nil, fmt.Errorf("read the download %s: %w", top, err)
	}
	return videos, subtitles, nil
}

func (s Sorter) place(
	tree Tree,
	shows map[string]string,
	top fs.DirEntry,
	videos, subtitles []download,
) {
	folder := ""
	if top.IsDir() {
		folder = top.Name()
	}
	var movies []download
	for _, v := range videos {
		ep, ok := parseEpisode(v.stem(), folder, s.ThisYear)
		if !ok {
			movies = append(movies, v)
			continue
		}
		show := ep.Show.String()
		if known, ok := shows[strings.ToLower(show)]; ok {
			show = known
		}
		shows[strings.ToLower(show)] = show
		dir := path.Join(show, fmt.Sprintf("Season %02d", ep.Season))
		name := fmt.Sprintf("%s S%02d%s", show, ep.Season, ep.Number)
		tree[path.Join(dir, "season.nfo")] = Entry{Content: seasonNFO(ep)}
		s.link(tree, dir, name, v, sidecars(v, subtitles, false))
	}
	s.placeMovies(tree, folder, movies, subtitles)
}

// placeMovies files the largest video under the name of its folder, because
// the file names in a release are often cut short. A video with a year of its
// own is a movie in a pack. Any other video is an extra.
func (s Sorter) placeMovies(tree Tree, folder string, movies, subtitles []download) {
	if len(movies) == 0 {
		return
	}
	slices.SortStableFunc(
		movies,
		func(a, b download) int { return int(min(1, max(-1, b.size-a.size))) },
	)
	var main title
	for i, v := range movies {
		own := parseMovie(v.stem(), s.ThisYear)
		if len(movies) > 1 && own.Year != 0 {
			s.linkMovie(tree, own, v, sidecars(v, subtitles, false))
			if main.Name == "" {
				main = own
			}
			continue
		}
		if i > 0 && main.Name != "" {
			s.link(tree, path.Join(main.String(), "extras"), v.stem(), v, nil)
			continue
		}
		main = own
		if folder != "" {
			main = parseMovie(folder, s.ThisYear)
		}
		s.linkMovie(tree, main, v, sidecars(v, subtitles, len(movies) == 1))
	}
}

func (s Sorter) linkMovie(tree Tree, t title, v download, subtitles map[string]download) {
	if t.Name == "" {
		t.Name = v.stem()
	}
	dir := t.String()
	if f := s.Franchises.Of(t.Name); f != "" {
		tree[path.Join(dir, "movie.nfo")] = Entry{Content: movieNFO(f)}
	}
	s.link(tree, dir, dir, v, subtitles)
}

// link adds a video and its subtitles. A second copy of a video gets its
// release name as a suffix, which Jellyfin shows as another version.
func (s Sorter) link(tree Tree, dir, name string, v download, subtitles map[string]download) {
	file := path.Join(dir, name+path.Ext(v.rel))
	taken := slices.ContainsFunc(videoExts, func(ext string) bool {
		_, ok := tree[path.Join(dir, name+ext)]
		return ok
	})
	if taken {
		name += " - " + v.stem()
		file = path.Join(dir, name+path.Ext(v.rel))
	}
	tree[file] = Entry{Target: path.Join(s.LinkRoot, v.rel)}
	for suffix, sub := range subtitles {
		tree[path.Join(dir, name+suffix)] = Entry{Target: path.Join(s.LinkRoot, sub.rel)}
	}
}

// sidecars returns the subtitles of a video by the suffix that they keep. If
// the video is alone in its download, every subtitle there is for it.
func sidecars(v download, subtitles []download, alone bool) map[string]download {
	found := map[string]download{}
	for _, sub := range subtitles {
		base := path.Base(sub.rel)
		if rest, ok := strings.CutPrefix(base, v.stem()); ok && strings.HasPrefix(rest, ".") {
			found[rest] = sub
		} else if alone {
			found["."+base] = sub
		}
	}
	return found
}

func escape(text string) string {
	var b strings.Builder
	// A strings.Builder cannot fail.
	_ = xml.EscapeText(&b, []byte(text))
	return b.String()
}

func movieNFO(franchise string) string {
	return "<movie><set><name>" + escape(franchise) + "</name></set></movie>\n"
}

// seasonNFO names the show in the title, because the season is next to movies
// in its franchise.
func seasonNFO(ep episode) string {
	season := fmt.Sprintf("Season %d", ep.Season)
	if ep.Season == 0 {
		season = "Specials"
	}
	return "<season><title>" + escape(ep.Show.Name+": "+season) + "</title></season>\n"
}

// Digest identifies the tree and the franchises. The tree alone does not show
// the franchise of a show.
func (t Tree) Digest(franchises Franchises) string {
	h := sha256.New()
	for _, f := range franchises {
		_, _ = fmt.Fprintf(h, "%q %q\n", f.name, f.prefixes)
	}
	for _, name := range slices.Sorted(maps.Keys(t)) {
		_, _ = fmt.Fprintf(h, "%q %q %q\n", name, t[name].Target, t[name].Content)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Write makes dir hold the tree and nothing else. It removes only links and
// metadata files, and fails on anything that it did not make.
func (t Tree) Write(dir string) error {
	if err := t.prune(dir); err != nil {
		return err
	}
	for name, e := range t {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if e.matches(p) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return fmt.Errorf("make the library folder: %w", err)
		}
		if err := e.write(p); err != nil {
			return fmt.Errorf("write the library: %w", err)
		}
	}
	return nil
}

func (e Entry) matches(p string) bool {
	if e.Target != "" {
		target, err := os.Readlink(p)
		return err == nil && target == e.Target
	}
	content, err := os.ReadFile(p)
	return err == nil && string(content) == e.Content
}

func (e Entry) write(p string) error {
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if e.Target != "" {
		return os.Symlink(e.Target, p)
	}
	return os.WriteFile(p, []byte(e.Content), 0o644)
}

func (t Tree) prune(dir string) error {
	var folders []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			folders = append(folders, p)
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if _, ok := t[filepath.ToSlash(rel)]; ok {
			return nil
		}
		if d.Type()&fs.ModeSymlink == 0 && filepath.Ext(p) != ".nfo" {
			return fmt.Errorf("%s is not a link, so den did not make it", p)
		}
		return os.Remove(p)
	})
	if err != nil {
		return fmt.Errorf("clean the library: %w", err)
	}
	// The deepest folders come last. A folder that still has files stays.
	for _, p := range slices.Backward(folders[1:]) {
		left, err := os.ReadDir(p)
		if err != nil {
			return fmt.Errorf("clean the library: %w", err)
		}
		if len(left) > 0 {
			continue
		}
		if err := os.Remove(p); err != nil {
			return fmt.Errorf("clean the library: %w", err)
		}
	}
	return nil
}
