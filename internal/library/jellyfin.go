package library

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// scanPoll is how often to ask if a library scan is complete.
const scanPoll = 2 * time.Second

// Jellyfin is a client of the server on den.
type Jellyfin struct {
	URL  string
	HTTP *http.Client

	token string
	user  string
}

type item struct {
	ID           string            `json:"Id"`
	Name         string            `json:"Name"`
	Type         string            `json:"Type"`
	SeriesID     string            `json:"SeriesId"`
	SeriesName   string            `json:"SeriesName"`
	Year         int               `json:"ProductionYear"`
	ProviderIDs  map[string]string `json:"ProviderIds"`
	ImageTags    map[string]string `json:"ImageTags"`
	LocationType string            `json:"LocationType"`
}

func (j *Jellyfin) send(
	ctx context.Context,
	method, path, contentType string,
	body []byte,
) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, j.URL+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("make a request to Jellyfin: %w", err)
	}
	auth := `MediaBrowser Client="den", Device="den", DeviceId="den-library", Version="1"`
	if j.token != "" {
		auth += `, Token="` + j.token + `"`
	}
	req.Header.Set("Authorization", auth)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := j.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ask Jellyfin: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read the answer of Jellyfin: %w", err)
	}
	if resp.StatusCode/100 != 2 {
		route, _, _ := strings.Cut(path, "?")
		return nil, fmt.Errorf("jellyfin answered %s to %s %s", resp.Status, method, route)
	}
	return answer, nil
}

// call sends in as JSON and reads the answer into out. Each can be nil.
func (j *Jellyfin) call(ctx context.Context, method, path string, in, out any) error {
	var body []byte
	contentType := ""
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return fmt.Errorf("encode a request to Jellyfin: %w", err)
		}
		contentType = "application/json"
	}
	answer, err := j.send(ctx, method, path, contentType, body)
	if err != nil || out == nil {
		return err
	}
	if err := json.Unmarshal(answer, out); err != nil {
		return fmt.Errorf("decode the answer of Jellyfin: %w", err)
	}
	return nil
}

// Login starts a session. Logout ends it.
func (j *Jellyfin) Login(ctx context.Context, name, password string) error {
	var session struct {
		AccessToken string
		User        struct {
			ID string `json:"Id"`
		}
	}
	login := map[string]string{"Username": name, "Pw": password}
	if err := j.call(
		ctx,
		http.MethodPost,
		"/Users/AuthenticateByName",
		login,
		&session,
	); err != nil {
		return err
	}
	j.token, j.user = session.AccessToken, session.User.ID
	return nil
}

// Logout ends the session.
func (j *Jellyfin) Logout(ctx context.Context) error {
	return j.call(ctx, http.MethodPost, "/Sessions/Logout", nil, nil)
}

type scanTask struct {
	Key   string
	State string
	Last  struct {
		End    string `json:"EndTimeUtc"`
		Status string
	} `json:"LastExecutionResult"`
}

func (j *Jellyfin) scanTask(ctx context.Context) (scanTask, error) {
	var tasks []scanTask
	if err := j.call(ctx, http.MethodGet, "/ScheduledTasks", nil, &tasks); err != nil {
		return scanTask{}, err
	}
	for _, t := range tasks {
		if t.Key == "RefreshLibrary" {
			return t, nil
		}
	}
	return scanTask{}, errors.New("jellyfin has no library scan task")
}

func (j *Jellyfin) waitForScan(ctx context.Context, done func(scanTask) bool) error {
	for {
		t, err := j.scanTask(ctx)
		if err != nil {
			return err
		}
		if t.State == "Idle" && done(t) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for the library scan: %w", ctx.Err())
		case <-time.After(scanPoll):
		}
	}
}

// scan runs a full library scan. A scan that is already in progress can miss
// new files, so it waits for that one first.
func (j *Jellyfin) scan(ctx context.Context) error {
	before := ""
	err := j.waitForScan(ctx, func(t scanTask) bool {
		before = t.Last.End
		return true
	})
	if err != nil {
		return err
	}
	if err := j.call(ctx, http.MethodPost, "/Library/Refresh", nil, nil); err != nil {
		return err
	}
	status := ""
	err = j.waitForScan(ctx, func(t scanTask) bool {
		status = t.Last.Status
		return t.Last.End != before
	})
	if err != nil {
		return err
	}
	if status != "Completed" {
		return fmt.Errorf("the library scan ended as %q", status)
	}
	return nil
}

func (j *Jellyfin) items(ctx context.Context, query string) ([]item, error) {
	var page struct{ Items []item }
	path := "/Items?fields=ProviderIds&userId=" + j.user + "&" + query
	if err := j.call(ctx, http.MethodGet, path, nil, &page); err != nil {
		return nil, err
	}
	return page.Items, nil
}

// identify gives metadata to a title that the scan did not match. Jellyfin
// reads the year of a release from its name, and Blade Runner 2099 is not from
// 2099. It accepts only a result with the same name.
func (j *Jellyfin) identify(ctx context.Context, it item) (bool, error) {
	search := map[string]any{"Name": it.Name}
	if it.Type == "Movie" && it.Year != 0 {
		search["Year"] = it.Year
	}
	var results []json.RawMessage
	path := "/Items/RemoteSearch/" + it.Type
	if err := j.call(
		ctx,
		http.MethodPost,
		path,
		map[string]any{"SearchInfo": search},
		&results,
	); err != nil {
		return false, err
	}
	for _, raw := range results {
		var found item
		if err := json.Unmarshal(raw, &found); err != nil {
			return false, fmt.Errorf("decode a search result: %w", err)
		}
		if found.ProviderIDs["Tmdb"] == "" || normalize(found.Name) != normalize(it.Name) {
			continue
		}
		err := j.call(ctx, http.MethodPost, "/Items/RemoteSearch/Apply/"+it.ID, raw, nil)
		return err == nil, err
	}
	return false, nil
}

func (j *Jellyfin) createGroup(ctx context.Context, name string, ids []string) (string, error) {
	var made struct {
		ID string `json:"Id"`
	}
	path := "/Collections?name=" + url.QueryEscape(name) + "&ids=" + strings.Join(ids, ",")
	err := j.call(ctx, http.MethodPost, path, nil, &made)
	return made.ID, err
}

func (j *Jellyfin) addToGroup(ctx context.Context, group string, ids []string) error {
	path := "/Collections/" + group + "/Items?ids=" + strings.Join(ids, ",")
	return j.call(ctx, http.MethodPost, path, nil, nil)
}

func (j *Jellyfin) deleteGroup(ctx context.Context, group string) error {
	return j.call(ctx, http.MethodDelete, "/Items/"+group, nil, nil)
}

// copyPoster gives a group the poster of one of its titles.
func (j *Jellyfin) copyPoster(ctx context.Context, from, to string) error {
	poster, err := j.send(ctx, http.MethodGet, "/Items/"+from+"/Images/Primary?format=Jpg", "", nil)
	if err != nil {
		return err
	}
	body := []byte(base64.StdEncoding.EncodeToString(poster))
	_, err = j.send(ctx, http.MethodPost, "/Items/"+to+"/Images/Primary", "image/jpeg", body)
	return err
}

// groupsFirst puts the franchises before the library on the home page, unless
// the user has an order of their own.
func (j *Jellyfin) groupsFirst(ctx context.Context) error {
	var me struct{ Configuration map[string]any }
	if err := j.call(ctx, http.MethodGet, "/Users/Me", nil, &me); err != nil {
		return err
	}
	if order, ok := me.Configuration["OrderedViews"].([]any); !ok || len(order) > 0 {
		return nil
	}
	var views struct {
		Items []struct {
			ID   string `json:"Id"`
			Type string `json:"CollectionType"`
		}
	}
	if err := j.call(ctx, http.MethodGet, "/UserViews?userId="+j.user, nil, &views); err != nil {
		return err
	}
	var first, rest []string
	for _, v := range views.Items {
		if v.Type == "boxsets" {
			first = append(first, v.ID)
		} else {
			rest = append(rest, v.ID)
		}
	}
	if len(first) == 0 {
		return nil
	}
	me.Configuration["OrderedViews"] = append(first, rest...)
	return j.call(
		ctx,
		http.MethodPost,
		"/Users/Configuration?userId="+j.user,
		me.Configuration,
		nil,
	)
}
