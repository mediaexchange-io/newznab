// Command newznab is a small command-line client that demonstrates the
// newznab library: one subcommand for each search function, one that shows
// the indexer's capabilities and one that downloads an NZB file.
//
// Usage:
//
//	newznab <command> [flags]
//
// The indexer's API endpoint and key are read from the -url and -apikey flags,
// or from the NEWZNAB_URL and NEWZNAB_APIKEY environment variables. Run
// "newznab <command> -h" for the flags a command accepts.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/mediaexchange-io/newznab"
)

// command is one subcommand: its name, a one-line summary for the usage
// message, and the function that runs it.
type command struct {
	name    string
	summary string
	run     func(ctx context.Context, args []string, stdout io.Writer) error
}

var commands = []command{
	{"caps", "show the indexer's search functions, categories and limits", runCaps},
	{"search", "free-text search across all categories", runSearch},
	{"tvsearch", "search for TV episodes", runTVSearch},
	{"moviesearch", "search for movies", runMovieSearch},
	{"musicsearch", "search for music", runMusicSearch},
	{"booksearch", "search for books", runBookSearch},
	{"get", "download a release's NZB file into the current directory", runGet},
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	switch {
	case errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errUsage):
		os.Exit(2)
	case err != nil:
		fmt.Fprintln(os.Stderr, "newznab:", err)
		os.Exit(1)
	}
}

// errUsage reports a command line that could not be parsed; the reason has
// already been printed.
var errUsage = errors.New("usage error")

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		usage(stderr)
		return errUsage
	}
	name := args[0]
	if name == "help" || name == "-h" || name == "-help" || name == "--help" {
		usage(stdout)
		return nil
	}
	for _, cmd := range commands {
		if cmd.name == name {
			return cmd.run(ctx, args[1:], stdout)
		}
	}
	fmt.Fprintf(stderr, "newznab: unknown command %q\n\n", name)
	usage(stderr)
	return errUsage
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: newznab <command> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, cmd := range commands {
		fmt.Fprintf(tw, "  %s\t%s\n", cmd.name, cmd.summary)
	}
	tw.Flush()
	fmt.Fprintln(w)
	fmt.Fprintln(w, `Run "newznab <command> -h" for a command's flags.`)
	fmt.Fprintln(w, "The endpoint and API key default to $NEWZNAB_URL and $NEWZNAB_APIKEY.")
}

// cli holds a subcommand's flag set and the connection flags every
// subcommand accepts.
type cli struct {
	fs      *flag.FlagSet
	url     string
	apiKey  string
	timeout time.Duration
	set     map[string]bool
}

func newCLI(name, args string) *cli {
	c := &cli{fs: flag.NewFlagSet(name, flag.ContinueOnError)}
	c.fs.StringVar(&c.url, "url", "", "indexer API endpoint `URL` (default $NEWZNAB_URL)")
	c.fs.StringVar(&c.apiKey, "apikey", "", "indexer API `key` (default $NEWZNAB_APIKEY)")
	c.fs.DurationVar(&c.timeout, "timeout", 30*time.Second, "HTTP request timeout")
	c.fs.Usage = func() {
		out := c.fs.Output()
		fmt.Fprintf(out, "Usage: newznab %s [flags]%s\n\nFlags:\n", name, args)
		c.fs.PrintDefaults()
	}
	return c
}

// parse parses args and records which flags were given, so that only those
// become options and the library sees exactly what the user asked for.
func (c *cli) parse(args []string) error {
	if err := c.fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return errUsage
	}
	c.set = make(map[string]bool)
	c.fs.Visit(func(f *flag.Flag) { c.set[f.Name] = true })
	return nil
}

func (c *cli) client() (*newznab.Client, error) {
	// The environment is read here rather than used as the flags' defaults,
	// so that -h never prints the API key.
	if !c.set["url"] {
		c.url = os.Getenv("NEWZNAB_URL")
	}
	if !c.set["apikey"] {
		c.apiKey = os.Getenv("NEWZNAB_APIKEY")
	}
	if c.url == "" {
		return nil, errors.New("no endpoint: pass -url or set NEWZNAB_URL")
	}
	return newznab.New(c.url, c.apiKey,
		newznab.WithHTTPClient(&http.Client{Timeout: c.timeout}))
}

// intList is a flag holding a comma-separated list of integers. It may also
// be repeated.
type intList []int

func (l *intList) String() string {
	s := make([]string, len(*l))
	for i, v := range *l {
		s[i] = strconv.Itoa(v)
	}
	return strings.Join(s, ",")
}

func (l *intList) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return fmt.Errorf("%q is not an integer", part)
		}
		*l = append(*l, n)
	}
	return nil
}

// stringList is a flag holding a comma-separated list of names. It may also
// be repeated.
type stringList []string

func (l *stringList) String() string { return strings.Join(*l, ",") }

func (l *stringList) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		*l = append(*l, strings.TrimSpace(part))
	}
	return nil
}

// imdbID is a flag holding an IMDb ID, with or without its "tt" prefix.
type imdbID int

func (id *imdbID) String() string { return strconv.Itoa(int(*id)) }

func (id *imdbID) Set(v string) error {
	n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(v), "tt"))
	if err != nil {
		return fmt.Errorf("%q is not an IMDb ID", v)
	}
	*id = imdbID(n)
	return nil
}

// printFeed writes a search result as a table.
func printFeed(w io.Writer, feed *newznab.RSS) error {
	items := feed.Channel.Items
	resp := feed.Channel.Response
	if len(items) == 0 {
		_, err := fmt.Fprintln(w, "No results.")
		return err
	}
	fmt.Fprintf(w, "Results %d-%d", resp.Offset+1, resp.Offset+len(items))
	if resp.Total > 0 {
		fmt.Fprintf(w, " of %d", resp.Total)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSIZE\tDATE\tCATEGORY\tTITLE")
	for _, item := range items {
		id, _ := item.ID()
		size := "-"
		if n, ok := item.Size(); ok {
			size = humanSize(n)
		}
		date := "-"
		if !item.PubDate.IsZero() {
			date = item.PubDate.Local().Format("2006-01-02 15:04")
		}
		cats := intList(item.CategoryIDs())
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", printable(id), size, date, cats.String(), printable(item.Title))
	}
	return tw.Flush()
}

// printable replaces control characters, which the indexer could use to send
// escape sequences to the terminal or break the table, with '?'.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
