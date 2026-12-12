package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fixtures maps each API function to the test data file served for it.
var fixtures = map[string]string{
	"caps":     "caps.xml",
	"search":   "search.xml",
	"tvsearch": "tvsearch.xml",
	"movie":    "moviesearch.xml",
	"music":    "musicsearch.xml",
	"book":     "booksearch.xml",
	"get":      "get.nzb",
}

// newServer serves the library's test data and records the last query.
func newServer(t *testing.T) (*httptest.Server, *url.Values) {
	t.Helper()
	var last url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		last = r.URL.Query()
		name, ok := fixtures[last.Get("t")]
		if !ok {
			http.Error(w, "unknown function", http.StatusBadRequest)
			return
		}
		http.ServeFile(w, r, filepath.Join(testdataDir, name))
	}))
	t.Cleanup(srv.Close)
	return srv, &last
}

func runCLI(t *testing.T, srv *httptest.Server, args ...string) (string, error) {
	t.Helper()
	full := append([]string{args[0], "-url", srv.URL + "/api", "-apikey", "secret"}, args[1:]...)
	var stdout, stderr bytes.Buffer
	err := run(context.Background(), full, &stdout, &stderr)
	return stdout.String(), err
}

func TestSearchCommands(t *testing.T) {
	tests := []struct {
		args []string
		want url.Values
	}{
		{
			[]string{"search", "-q", "linux iso", "-cat", "4000,4010", "-group", "a.b.c", "-limit", "5", "-extended"},
			url.Values{"t": {"search"}, "q": {"linux iso"}, "cat": {"4000,4010"}, "group": {"a.b.c"}, "limit": {"5"}, "extended": {"1"}},
		},
		{
			[]string{"tvsearch", "-tvdbid", "73739", "-imdbid", "tt0411008", "-season", "1", "-ep", "2"},
			url.Values{"t": {"tvsearch"}, "tvdbid": {"73739"}, "imdbid": {"0411008"}, "season": {"1"}, "ep": {"2"}},
		},
		{
			[]string{"moviesearch", "-tmdbid", "603", "-genre", "Action", "-maxage", "30"},
			url.Values{"t": {"movie"}, "tmdbid": {"603"}, "genre": {"Action"}, "maxage": {"30"}},
		},
		{
			[]string{"musicsearch", "-artist", "Miles Davis", "-album", "Kind of Blue", "-year", "1959", "-genreids", "1,2"},
			url.Values{"t": {"music"}, "artist": {"Miles Davis"}, "album": {"Kind of Blue"}, "year": {"1959"}, "genre": {"1,2"}},
		},
		{
			[]string{"booksearch", "-title", "Dune", "-author", "Frank Herbert", "-offset", "10"},
			url.Values{"t": {"book"}, "title": {"Dune"}, "author": {"Frank Herbert"}, "offset": {"10"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.args[0], func(t *testing.T) {
			srv, last := newServer(t)
			out, err := runCLI(t, srv, tt.args...)
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			for name, want := range tt.want {
				if got := last.Get(name); got != want[0] {
					t.Errorf("parameter %s = %q, want %q", name, got, want[0])
				}
			}
			if !strings.Contains(out, "TITLE") || strings.Count(out, "\n") < 4 {
				t.Errorf("output has no result table:\n%s", out)
			}
		})
	}
}

func TestCaps(t *testing.T) {
	srv, last := newServer(t)
	out, err := runCLI(t, srv, "caps")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	want := url.Values{"t": {"caps"}, "apikey": {"secret"}, "o": {"xml"}}
	if got := *last; !reflect.DeepEqual(got, want) {
		t.Errorf("query = %v, want %v", got, want)
	}
	for _, want := range []string{
		"Newznab 1.0",
		"default 50, max 100",
		"400 days",
		"available, open",
		"tv-search     yes        q,rid,tvdbid,imdbid,tvmazeid,season,ep",
		"book-search   no         title,author",
		"1000     Console",
		"1010       NDS",
		"1000001  Debian",
		"Genres:",
		"alt.binaries.teevee",
		"Tags:",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}

	if _, err := runCLI(t, srv, "caps", "extra"); err == nil || !strings.Contains(err.Error(), `unexpected argument "extra"`) {
		t.Errorf("err = %v, want unexpected argument", err)
	}
}

func TestUnsetFlagsAreNotSent(t *testing.T) {
	srv, last := newServer(t)
	if _, err := runCLI(t, srv, "search"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"q", "cat", "limit", "offset", "maxage", "extended", "del", "group"} {
		if last.Has(name) {
			t.Errorf("parameter %s sent without its flag", name)
		}
	}
}

func TestLibraryValidation(t *testing.T) {
	srv, _ := newServer(t)
	_, err := runCLI(t, srv, "tvsearch", "-ep", "2")
	if err == nil || !strings.Contains(err.Error(), "episode requires a season") {
		t.Fatalf("err = %v, want the library's validation error", err)
	}
}

func TestGet(t *testing.T) {
	srv, last := newServer(t)
	t.Chdir(t.TempDir())

	out, err := runCLI(t, srv, "get", "abc123")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := last.Get("id"); got != "abc123" {
		t.Errorf("id = %q, want abc123", got)
	}
	const name = "The.Odyssey.2026.1080p.UHD.BluRay.DTS-HD.MA.5.1.HDR.x265-CAPTCHA.nzb"
	want, err := os.ReadFile(filepath.Join(testdataDir, "get.nzb"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("NZB not saved as %s: %v (output %q)", name, err, out)
	}
	if !bytes.Equal(got, want) {
		t.Error("saved NZB differs from the one served")
	}

	// A second download must not overwrite the first.
	if _, err := runCLI(t, srv, "get", "abc123"); !errors.Is(err, os.ErrExist) {
		t.Errorf("second get: err = %v, want os.ErrExist", err)
	}

	// -title overrides the title in the NZB.
	if _, err := runCLI(t, srv, "get", "-id", "abc123", "-title", "My: Release/1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("My_ Release_1.nzb"); err != nil {
		t.Errorf("-title not used for the filename: %v", err)
	}
}

// testdataDir is the absolute path of the library's test data, so that it
// can still be found after a test changes directory.
var testdataDir = func() string {
	dir, _ := filepath.Abs(filepath.Join("..", "..", "testdata"))
	return dir
}()

func TestSafeFilename(t *testing.T) {
	tests := map[string]string{
		"Plain.Title-GRP":   "Plain.Title-GRP",
		"../../etc/passwd":  "_.._etc_passwd",
		"  ..hidden  ":      "hidden",
		`a\b:c*d?e"f<g>h|i`: "a_b_c_d_e_f_g_h_i",
		"tab\there":         "tab_here",
		"...":               "release",
		"":                  "release",
		"NUL":               "NUL_",
		"con":               "con_",
		"Aux.Some.Release":  "Aux_.Some.Release",
		"CON .x":            "CON _.x",
		"com1":              "com1_",
		"LPT9.txt":          "LPT9_.txt",
		"COM10":             "COM10",
		"Console":           "Console",
	}
	for in, want := range tests {
		if got := safeFilename(in); got != want {
			t.Errorf("safeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrintable(t *testing.T) {
	in := "Foo\x1b]0;evil\x07\x1b[2J\tB\nC\u0085Ünïcode"
	want := "Foo?]0;evil??[2J?B?C?Ünïcode"
	if got := printable(in); got != want {
		t.Errorf("printable(%q) = %q, want %q", in, got, want)
	}
}
