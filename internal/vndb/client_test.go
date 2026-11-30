package vndb

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	client := New(server.Client().Transport)
	client.endpoint = server.URL + "/vn"
	client.spacing = 0
	return client
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestKanaSearchAndLookup(t *testing.T) {
	search, detail := fixture(t, "search"), fixture(t, "detail")
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Filters []string
			Fields  string
			Sort    string
			Results int
		}
		if r.Method != "POST" || r.URL.Path != "/vn" || r.Header.Get("Authorization") != "" ||
			json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Filters) != 3 {
			t.Error("unexpected Kana request")
			w.WriteHeader(400)
			return
		}
		if req.Filters[0] == "search" {
			if req.Filters[2] != "海物語" || req.Sort != "searchrank" || req.Results != 5 || strings.Contains(req.Fields, "description") {
				t.Errorf("unexpected title filter: %+v", req)
			}
			w.Write(search)
			return
		}
		if req.Filters[0] != "id" || req.Filters[2] != "v100" || req.Results != 1 {
			t.Errorf("unexpected exact query: %+v", req)
		}
		if strings.Contains(req.Fields, "description") {
			w.Write(detail)
			return
		}
		w.Write([]byte(`{"results":[{"id":"v100","title":"Synthetic 海"}],"more":false}`))
	})
	ctx := context.Background()
	rows, err := client.Search(ctx, " 海物語 ")
	if err != nil || len(rows) != 3 || rows[0].ID != "v100" || rows[0].Year != "2004" || rows[0].Preview == "" ||
		rows[1].Year != "2005" || rows[1].Preview != "" || rows[2].Year != "" || rows[2].Preview != "" {
		t.Fatalf("search = %+v, %v", rows, err)
	}
	exact, err := client.Search(ctx, "V100")
	if err != nil || len(exact) != 1 || exact[0].ID != "v100" || exact[0].OriginalTitle != "" {
		t.Fatalf("exact = %+v, %v", exact, err)
	}
	got, err := client.Lookup(ctx, "v100")
	if err != nil || got.Metadata.Released != "2004-04" || !got.HasCover || len(got.Metadata.Aliases) != 1 ||
		got.Synopsis != "Visible reference  <b>literal</b>" {
		t.Fatalf("detail = %+v, %v", got, err)
	}
	if _, err := client.Confirmed(got.Ticket); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{`C:\作品\game.exe`, "C:/works/game.exe", "/Users/someone/game.exe", "file:///tmp/game.exe", `"/Users/someone/game.exe"`} {
		_, err := client.Search(ctx, path)
		checkCode(t, err, "VNDB_QUERY")
	}
	for input, want := range map[string]string{"2004": "2004", "2020-02-29": "2020-02-29", "2021-02-29": "", "TBA": "TBA", "2004-99": "", "": ""} {
		if got := releaseDate(input); got != want {
			t.Errorf("%q = %q; want %q", input, got, want)
		}
	}
}

func TestKanaFailures(t *testing.T) {
	for _, tc := range []struct {
		status     int
		json, code string
	}{
		{200, `{"results":[],"more":false}`, ""},
		{200, `{"other":[]}`, "VNDB_RESPONSE"},
		{200, `bad json`, "VNDB_RESPONSE"},
		{429, "", "VNDB_RATE_LIMIT"},
		{503, "", "VNDB_SERVER"},
		{400, "", "VNDB_HTTP"},
	} {
		t.Run(tc.code+tc.json, func(t *testing.T) {
			var calls atomic.Int32
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Retry-After", "120")
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.json))
			})
			rows, err := client.Search(context.Background(), "sample")
			if tc.code == "" {
				if err != nil || rows == nil || len(rows) != 0 {
					t.Fatalf("empty = %+v, %v", rows, err)
				}
			} else {
				checkCode(t, err, tc.code)
			}
			if tc.status == 429 {
				_, err := client.Search(context.Background(), "other")
				checkCode(t, err, "VNDB_RATE_LIMIT")
				if calls.Load() != 1 {
					t.Fatalf("rate limit retried %d times", calls.Load())
				}
			}
		})
	}
}

func TestKanaTimeoutAndCancellation(t *testing.T) {
	started := make(chan struct{}, 2)
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		started <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	})
	client.http.Timeout = 120 * time.Millisecond
	_, err := client.Search(context.Background(), "timeout")
	checkCode(t, err, "VNDB_TIMEOUT")
	<-started

	client.http.Timeout = time.Second
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan error, 1)
	go func() { _, err := client.Search(ctx, "cancel"); out <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("cancellation query did not start")
	}
	cancel()
	checkCode(t, <-out, "VNDB_CANCELLED")
}

func TestTrustedImageAndRedirect(t *testing.T) {
	for _, uri := range []string{
		"http://t.vndb.org/cv/01/101.jpg", "https://t.vndb.org.evil.test/cv/01/101.jpg",
		"https://t.vndb.org:443/cv/01/101.jpg", "https://name@t.vndb.org/cv/01/101.jpg",
		"https://t.vndb.org/cv/01/101.jpg?private=x", "https://t.vndb.org/away/01/101.jpg",
		"https://t.vndb.org/cv/01/../101.jpg",
	} {
		if _, err := trustedImage(uri); err == nil {
			t.Fatalf("accepted untrusted image %s", uri)
		}
	}
	calls := 0
	client := New(transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		h := http.Header{"Location": {"https://other.test/image.jpg"}}
		return &http.Response{StatusCode: 302, Header: h, Body: http.NoBody}, nil
	}))
	if _, err := client.download(context.Background(), "https://t.vndb.org/cv/01/101.jpg", 100); err == nil || calls != 1 {
		t.Fatalf("redirect handling: %d requests, %v", calls, err)
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func checkCode(t *testing.T, err error, code string) {
	t.Helper()
	var found Error
	if !errors.As(err, &found) || found.Code != code {
		t.Fatalf("want %s; got %v", code, err)
	}
}
