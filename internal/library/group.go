package library

import (
	"context"
	"fmt"
	"io"
	"slices"
)

// group is a Jellyfin collection, which the user sees as a franchise.
type group struct {
	item
	members []item
}

func (g group) has(id string) bool {
	return slices.ContainsFunc(g.members, func(m item) bool { return m.ID == id })
}

// Group scans the library and puts every movie and every season in a group.
// Jellyfin itself groups the movies that share a TMDB collection, or that have
// a franchise in their movie.nfo.
func (j *Jellyfin) Group(ctx context.Context, franchises Franchises, log io.Writer) error {
	if err := j.scan(ctx); err != nil {
		return err
	}
	if err := j.identifyAll(ctx, log); err != nil {
		return err
	}
	titles, err := j.items(ctx, "recursive=true&includeItemTypes=Movie,Series")
	if err != nil {
		return err
	}
	seasons, err := j.items(ctx, "recursive=true&includeItemTypes=Season")
	if err != nil {
		return err
	}
	groups, err := j.groups(ctx)
	if err != nil {
		return err
	}
	for _, name := range missing(titles, seasons, groups, franchises) {
		if err := j.addMissing(ctx, name, groups); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(log, "grouped %d new in %s\n", len(name.ids), name.group)
	}
	if groups, err = j.groups(ctx); err != nil {
		return err
	}
	if err := j.tidy(ctx, groups, franchises, log); err != nil {
		return err
	}
	return j.groupsFirst(ctx)
}

func (j *Jellyfin) identifyAll(ctx context.Context, log io.Writer) error {
	titles, err := j.items(ctx, "recursive=true&includeItemTypes=Movie,Series")
	if err != nil {
		return err
	}
	matched := false
	for _, t := range titles {
		if t.ProviderIDs["Tmdb"] != "" {
			continue
		}
		ok, err := j.identify(ctx, t)
		if err != nil {
			return err
		}
		if !ok {
			_, _ = fmt.Fprintf(log, "no metadata for %s; use Identify in Jellyfin\n", t.Name)
		}
		matched = matched || ok
	}
	if !matched {
		return nil
	}
	// The TMDB collection of a new match takes effect at the next scan.
	return j.scan(ctx)
}

func (j *Jellyfin) groups(ctx context.Context) ([]group, error) {
	sets, err := j.items(ctx, "recursive=true&includeItemTypes=BoxSet")
	if err != nil {
		return nil, err
	}
	groups := make([]group, 0, len(sets))
	for _, set := range sets {
		members, err := j.items(ctx, "parentId="+set.ID)
		if err != nil {
			return nil, err
		}
		groups = append(groups, group{item: set, members: members})
	}
	return groups, nil
}

// addition is the items that a group does not have yet.
type addition struct {
	group string
	ids   []string
}

// missing returns what to add to each group, in the order of the titles.
func missing(titles, seasons []item, groups []group, franchises Franchises) []addition {
	var adds []addition
	add := func(name, id string) {
		i := slices.IndexFunc(adds, func(a addition) bool { return a.group == name })
		if i < 0 {
			adds = append(adds, addition{group: name})
			i = len(adds) - 1
		}
		adds[i].ids = append(adds[i].ids, id)
	}
	for _, t := range titles {
		listed := franchises.Of(t.Name)
		name := listed
		if name == "" {
			name = t.Name
		}
		in := func(id string) bool {
			return slices.ContainsFunc(groups, func(g group) bool {
				return g.has(id) && (listed == "" || g.Name == listed)
			})
		}
		if t.Type == "Movie" {
			if !in(t.ID) {
				add(name, t.ID)
			}
			continue
		}
		for _, s := range seasons {
			// A virtual season has no files, only metadata.
			if s.SeriesID == t.ID && s.LocationType != "Virtual" && !in(s.ID) {
				add(name, s.ID)
			}
		}
	}
	return adds
}

func (j *Jellyfin) addMissing(ctx context.Context, a addition, groups []group) error {
	for _, g := range groups {
		if g.Name == a.group {
			return j.addToGroup(ctx, g.ID, a.ids)
		}
	}
	_, err := j.createGroup(ctx, a.group, a.ids)
	return err
}

// stale reports a group that has nothing to show. A title with no franchise
// has a group with its own name, and that group is of no use after the title
// goes in a real one.
func stale(g group, groups []group, franchises Franchises) bool {
	for _, m := range g.members {
		if m.Name != g.Name && m.SeriesName != g.Name {
			return false
		}
	}
	if len(g.members) == 0 {
		return true
	}
	listed := franchises.Of(g.Name)
	return slices.ContainsFunc(groups, func(other group) bool {
		if other.ID == g.ID || (other.Name != listed && len(other.members) <= len(g.members)) {
			return false
		}
		return !slices.ContainsFunc(g.members, func(m item) bool { return !other.has(m.ID) })
	})
}

func (j *Jellyfin) tidy(
	ctx context.Context,
	groups []group,
	franchises Franchises,
	log io.Writer,
) error {
	for _, g := range groups {
		if stale(g, groups, franchises) {
			if err := j.deleteGroup(ctx, g.ID); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(log, "removed the group %s\n", g.Name)
			continue
		}
		if g.ImageTags["Primary"] != "" {
			continue
		}
		i := slices.IndexFunc(g.members, func(m item) bool { return m.ImageTags["Primary"] != "" })
		if i < 0 {
			continue
		}
		if err := j.copyPoster(ctx, g.members[i].ID, g.ID); err != nil {
			return err
		}
	}
	return nil
}
