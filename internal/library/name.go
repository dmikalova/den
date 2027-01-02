// Package library sorts the completed downloads into a tree of links that
// Jellyfin can read, and groups the videos there by franchise. docs/jellyfin.md
// explains the result.
package library

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	episodeName = regexp.MustCompile(
		`(?i)^(.*?)(?:^|[ ._-]+)s(\d{1,2})[ ._]?(e\d{1,3}(?:-?e\d{1,3})*)(?:[^0-9a-z]|$)`,
	)
	seasonName  = regexp.MustCompile(`(?i)^(.+?)[ ._-]+s\d{1,2}(?:[^0-9a-z]|$)`)
	yearToken   = regexp.MustCompile(`^[(\[]?((?:19|20)\d\d)[)\]]?$`)
	qualityWord = regexp.MustCompile(
		`(?i)^[(\[]?(?:\d{3,4}p|4k|uhd|blu-?ray|web-?dl|webrip|hdtv|bdrip|brrip|dvdrip|remux|hdr10\+?|[xh]26[45]|hevc)\b`,
	)
	groupPrefix = regexp.MustCompile(`^\[[^\]]*\][ ._-]*`)
)

// title is a movie or a show as its release name gives it.
type title struct {
	Name string
	Year int
}

// String returns the folder name that Jellyfin identifies the title by.
func (t title) String() string {
	if t.Year == 0 {
		return t.Name
	}
	return fmt.Sprintf("%s (%d)", t.Name, t.Year)
}

type episode struct {
	Show   title
	Season int
	// Number is the episode part of the name, such as E01 or E01-E02.
	Number string
}

func words(release string) []string {
	release = groupPrefix.ReplaceAllString(release, "")
	return strings.Fields(strings.NewReplacer(".", " ", "_", " ").Replace(release))
}

func joinTitle(parts []string) string {
	return strings.Trim(strings.Join(parts, " "), " -([")
}

// parseMovie reads a movie title. The last possible year is the release year,
// because a title can have a year of its own, as Blade Runner 2049 does.
func parseMovie(release string, thisYear int) title {
	parts := words(release)
	end := len(parts)
	for i, w := range parts {
		if i > 0 && qualityWord.MatchString(w) {
			end = i
			break
		}
	}
	for i := end - 1; i > 0; i-- {
		if year := releaseYear(parts[i], thisYear); year != 0 {
			return title{Name: joinTitle(parts[:i]), Year: year}
		}
	}
	return title{Name: joinTitle(parts[:end])}
}

// releaseYear returns 0 for a word that is not a year, or that is too late to
// be the year of a release.
func releaseYear(word string, thisYear int) int {
	m := yearToken.FindStringSubmatch(word)
	if m == nil {
		return 0
	}
	year, err := strconv.Atoi(m[1])
	if err != nil || year > thisYear+1 {
		return 0
	}
	return year
}

// parseEpisode reads an episode from a file name. The folder gives the show if
// the file name starts with the season.
func parseEpisode(file, folder string, thisYear int) (episode, bool) {
	m := episodeName.FindStringSubmatch(groupPrefix.ReplaceAllString(file, ""))
	if m == nil {
		return episode{}, false
	}
	show := m[1]
	if show == "" {
		s := seasonName.FindStringSubmatch(folder)
		if s == nil {
			return episode{}, false
		}
		show = s[1]
	}
	season, err := strconv.Atoi(m[2])
	if err != nil {
		return episode{}, false
	}
	return episode{
		Show:   parseShow(show, thisYear),
		Season: season,
		Number: strings.ToUpper(m[3]),
	}, true
}

func parseShow(release string, thisYear int) title {
	parts := words(release)
	if last := len(parts) - 1; last > 0 {
		if year := releaseYear(parts[last], thisYear); year != 0 {
			return title{Name: joinTitle(parts[:last]), Year: year}
		}
	}
	return title{Name: joinTitle(parts)}
}

// normalize makes two spellings of one title equal: a release name has no
// colons or apostrophes.
func normalize(name string) string {
	name = strings.NewReplacer("'", "", "’", "", "&", " and ").Replace(strings.ToLower(name))
	return strings.Join(strings.FieldsFunc(name, func(r rune) bool {
		return r < 128 && (r < '0' || r > '9') && (r < 'a' || r > 'z')
	}), " ")
}
