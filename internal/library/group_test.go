package library

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestFranchises(t *testing.T) {
	f, err := os.Open("../../mgmt/user/files/jellyfin/franchises.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	list, err := ParseFranchises(f)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"Blade Runner: Black Out 2022":                "Blade Runner",
		"2048: Nowhere to Run":                        "Blade Runner",
		"Fantastic Beasts: The Crimes of Grindelwald": "Wizarding World",
		"Harry Potter":                                "Wizarding World",
		"Blade Runners":                               "",
		"Arrival":                                     "",
	} {
		if got := list.Of(name); got != want {
			t.Errorf("Of(%q) = %q, want %q", name, got, want)
		}
	}
	if _, err := ParseFranchises(strings.NewReader("no titles")); err == nil {
		t.Error("no error for a line with no titles")
	}
}

func TestMissing(t *testing.T) {
	titles := []item{
		{ID: "br", Name: "Blade Runner", Type: "Movie"},
		{ID: "arrival", Name: "Arrival", Type: "Movie"},
		{ID: "matrix", Name: "The Matrix", Type: "Movie"},
		{ID: "2099", Name: "Blade Runner 2099", Type: "Series"},
		{ID: "show", Name: "Show", Type: "Series"},
	}
	seasons := []item{
		{ID: "2099s1", SeriesID: "2099"},
		{ID: "2099s2", SeriesID: "2099", LocationType: "Virtual"},
		{ID: "shows1", SeriesID: "show"},
		{ID: "shows2", SeriesID: "show"},
	}
	groups := []group{
		{ID: "g1", Name: "Blade Runner", members: []item{{ID: "br"}}},
		{ID: "g2", Name: "The Matrix Collection", members: []item{{ID: "matrix"}}},
	}
	list := Franchises{{name: "Blade Runner", prefixes: []string{"blade runner"}}}
	want := []addition{
		{group: "Arrival", ids: []string{"arrival"}},
		{group: "Blade Runner", ids: []string{"2099s1"}},
		{group: "Show", ids: []string{"shows1", "shows2"}},
	}
	if got := missing(titles, seasons, groups, list); !reflect.DeepEqual(got, want) {
		t.Errorf("missing = %+v, want %+v", got, want)
	}
}

func TestStale(t *testing.T) {
	dune := item{ID: "dune", Name: "Dune"}
	season := item{ID: "s1", Name: "Show: Season 1", SeriesName: "Show"}
	groups := []group{
		{ID: "1", Name: "Dune", members: []item{dune}},
		{ID: "2", Name: "Dune Collection", members: []item{dune, {ID: "dune2"}}},
		{ID: "3", Name: "Favorites", members: []item{dune}},
		{ID: "4", Name: "Show", members: []item{season}},
		{ID: "5", Name: "Listed", members: []item{season}},
		{ID: "6", Name: "Empty"},
	}
	list := Franchises{{name: "Listed", prefixes: []string{"show"}}}
	want := map[string]bool{"Dune": true, "Show": true, "Empty": true}
	for _, g := range groups {
		if got := stale(g, groups, list); got != want[g.Name] {
			t.Errorf("stale(%s) = %v", g.Name, got)
		}
	}
	if stale(groups[0], groups[:1], nil) || stale(groups[3], groups[3:4], list) {
		t.Error("a title that is in no other group keeps its own")
	}
}
