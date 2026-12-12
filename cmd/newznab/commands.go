package main

import (
	"context"
	"fmt"
	"io"

	"github.com/mediaexchange-io/newznab"
)

// commonFlags are the flags for the options every search function accepts.
type commonFlags struct {
	query    string
	cats     intList
	attrs    stringList
	extended bool
	limit    int
	offset   int
	maxAge   int
	del      bool
}

func addCommonFlags(c *cli) *commonFlags {
	f := new(commonFlags)
	c.fs.StringVar(&f.query, "q", "", "free-text `query`")
	c.fs.Var(&f.cats, "cat", "comma-separated category `IDs`")
	c.fs.Var(&f.attrs, "attrs", "comma-separated extended attribute `names` to return")
	c.fs.BoolVar(&f.extended, "extended", false, "return all extended attributes")
	c.fs.IntVar(&f.limit, "limit", 0, "maximum number of results")
	c.fs.IntVar(&f.offset, "offset", 0, "number of results to skip")
	c.fs.IntVar(&f.maxAge, "maxage", 0, "only releases posted in the last `days`")
	c.fs.BoolVar(&f.del, "del", false, "delete the releases found from the user's cart")
	return f
}

func (f *commonFlags) options(set map[string]bool) []newznab.CommonOption {
	var opts []newznab.CommonOption
	if set["q"] {
		opts = append(opts, newznab.WithQuery(f.query))
	}
	if set["cat"] {
		opts = append(opts, newznab.WithCategories(f.cats...))
	}
	if set["attrs"] {
		opts = append(opts, newznab.WithAttrs(f.attrs...))
	}
	if f.extended {
		opts = append(opts, newznab.WithExtended())
	}
	if set["limit"] {
		opts = append(opts, newznab.WithLimit(f.limit))
	}
	if set["offset"] {
		opts = append(opts, newznab.WithOffset(f.offset))
	}
	if set["maxage"] {
		opts = append(opts, newznab.WithMaxAge(f.maxAge))
	}
	if f.del {
		opts = append(opts, newznab.WithDeleteFromCart())
	}
	return opts
}

// idFlags are the flags for the show and movie IDs that TVSearch and
// MovieSearch both accept.
type idFlags struct {
	imdb  imdbID
	tmdb  int
	trakt int
}

func addIDFlags(c *cli) *idFlags {
	f := new(idFlags)
	c.fs.Var(&f.imdb, "imdbid", "IMDb `ID`, with or without the tt prefix")
	c.fs.IntVar(&f.tmdb, "tmdbid", 0, "TMDB `ID`")
	c.fs.IntVar(&f.trakt, "traktid", 0, "Trakt `ID`")
	return f
}

func (f *idFlags) options(set map[string]bool) []newznab.IDOption {
	var opts []newznab.IDOption
	if set["imdbid"] {
		opts = append(opts, newznab.WithIMDbID(int(f.imdb)))
	}
	if set["tmdbid"] {
		opts = append(opts, newznab.WithTMDBID(f.tmdb))
	}
	if set["traktid"] {
		opts = append(opts, newznab.WithTraktID(f.trakt))
	}
	return opts
}

// searchCLI parses args for a search subcommand and returns a client for it.
func searchCLI(c *cli, args []string) (*newznab.Client, error) {
	if err := c.parse(args); err != nil {
		return nil, err
	}
	if c.fs.NArg() > 0 {
		return nil, fmt.Errorf("unexpected argument %q", c.fs.Arg(0))
	}
	return c.client()
}

func runSearch(ctx context.Context, args []string, stdout io.Writer) error {
	c := newCLI("search", "")
	common := addCommonFlags(c)
	var groups stringList
	c.fs.Var(&groups, "group", "comma-separated Usenet `groups` to search")
	client, err := searchCLI(c, args)
	if err != nil {
		return err
	}

	var opts []newznab.SearchOption
	for _, o := range common.options(c.set) {
		opts = append(opts, o)
	}
	if c.set["group"] {
		opts = append(opts, newznab.WithGroups(groups...))
	}
	feed, err := client.Search(ctx, opts...)
	if err != nil {
		return err
	}
	return printFeed(stdout, feed)
}

func runTVSearch(ctx context.Context, args []string, stdout io.Writer) error {
	c := newCLI("tvsearch", "")
	common := addCommonFlags(c)
	ids := addIDFlags(c)
	var tvdb, tvmaze, rage int
	var season, episode string
	c.fs.IntVar(&tvdb, "tvdbid", 0, "TheTVDB `ID`")
	c.fs.IntVar(&tvmaze, "tvmazeid", 0, "TVMaze `ID`")
	c.fs.IntVar(&rage, "rid", 0, "TVRage `ID`")
	c.fs.StringVar(&season, "season", "", "`season` number, or a year for daily shows")
	c.fs.StringVar(&episode, "ep", "", "`episode` number, or a month/day for daily shows (needs -season)")
	client, err := searchCLI(c, args)
	if err != nil {
		return err
	}

	var opts []newznab.TVSearchOption
	for _, o := range common.options(c.set) {
		opts = append(opts, o)
	}
	for _, o := range ids.options(c.set) {
		opts = append(opts, o)
	}
	if c.set["tvdbid"] {
		opts = append(opts, newznab.WithTVDBID(tvdb))
	}
	if c.set["tvmazeid"] {
		opts = append(opts, newznab.WithTVMazeID(tvmaze))
	}
	if c.set["rid"] {
		opts = append(opts, newznab.WithRageID(rage))
	}
	if c.set["season"] {
		opts = append(opts, newznab.WithSeason(season))
	}
	if c.set["ep"] {
		opts = append(opts, newznab.WithEpisode(episode))
	}
	feed, err := client.TVSearch(ctx, opts...)
	if err != nil {
		return err
	}
	return printFeed(stdout, feed)
}

func runMovieSearch(ctx context.Context, args []string, stdout io.Writer) error {
	c := newCLI("moviesearch", "")
	common := addCommonFlags(c)
	ids := addIDFlags(c)
	var genre string
	c.fs.StringVar(&genre, "genre", "", "movie `genre` name")
	client, err := searchCLI(c, args)
	if err != nil {
		return err
	}

	var opts []newznab.MovieSearchOption
	for _, o := range common.options(c.set) {
		opts = append(opts, o)
	}
	for _, o := range ids.options(c.set) {
		opts = append(opts, o)
	}
	if c.set["genre"] {
		opts = append(opts, newznab.WithGenre(genre))
	}
	feed, err := client.MovieSearch(ctx, opts...)
	if err != nil {
		return err
	}
	return printFeed(stdout, feed)
}

func runMusicSearch(ctx context.Context, args []string, stdout io.Writer) error {
	c := newCLI("musicsearch", "")
	common := addCommonFlags(c)
	var artist, album, label, track string
	var year int
	var genres intList
	c.fs.StringVar(&artist, "artist", "", "`artist` name")
	c.fs.StringVar(&album, "album", "", "`album` title")
	c.fs.StringVar(&label, "label", "", "record `label`")
	c.fs.StringVar(&track, "track", "", "`track` title")
	c.fs.IntVar(&year, "year", 0, "four-digit release `year`")
	c.fs.Var(&genres, "genreids", "comma-separated music genre `IDs`")
	client, err := searchCLI(c, args)
	if err != nil {
		return err
	}

	var opts []newznab.MusicSearchOption
	for _, o := range common.options(c.set) {
		opts = append(opts, o)
	}
	if c.set["artist"] {
		opts = append(opts, newznab.WithArtist(artist))
	}
	if c.set["album"] {
		opts = append(opts, newznab.WithAlbum(album))
	}
	if c.set["label"] {
		opts = append(opts, newznab.WithLabel(label))
	}
	if c.set["track"] {
		opts = append(opts, newznab.WithTrack(track))
	}
	if c.set["year"] {
		opts = append(opts, newznab.WithYear(year))
	}
	if c.set["genreids"] {
		opts = append(opts, newznab.WithGenreIDs(genres...))
	}
	feed, err := client.MusicSearch(ctx, opts...)
	if err != nil {
		return err
	}
	return printFeed(stdout, feed)
}

func runBookSearch(ctx context.Context, args []string, stdout io.Writer) error {
	c := newCLI("booksearch", "")
	common := addCommonFlags(c)
	var title, author string
	c.fs.StringVar(&title, "title", "", "book `title`")
	c.fs.StringVar(&author, "author", "", "`author` name")
	client, err := searchCLI(c, args)
	if err != nil {
		return err
	}

	var opts []newznab.BookSearchOption
	for _, o := range common.options(c.set) {
		opts = append(opts, o)
	}
	if c.set["title"] {
		opts = append(opts, newznab.WithTitle(title))
	}
	if c.set["author"] {
		opts = append(opts, newznab.WithAuthor(author))
	}
	feed, err := client.BookSearch(ctx, opts...)
	if err != nil {
		return err
	}
	return printFeed(stdout, feed)
}
