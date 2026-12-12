package newznab

import (
	"context"
	"net/url"
	"strings"
)

// MovieSearchOption sets a parameter of Client.MovieSearch. The options that
// MovieSearch shares with other search functions are CommonOption values
// and, for the movie IDs WithIMDbID, WithTMDBID and WithTraktID, IDOption
// values; WithGenre is specific to MovieSearch. Options are applied in
// order. Options that take a single value replace the value of an earlier
// option of the same kind; options that take a list add to it.
type MovieSearchOption interface {
	applyMovieSearch(*movieSearchParams)
}

// movieSearchOption sets a parameter that only Client.MovieSearch accepts.
type movieSearchOption func(*movieSearchParams)

func (o movieSearchOption) applyMovieSearch(p *movieSearchParams) { o(p) }

// movieSearchParams holds the parameters of a t=movie request. The movie
// parameters are sent only when set.
type movieSearchParams struct {
	commonParams
	ids      mediaIDs
	genre    string
	genreSet bool
}

// WithGenre restricts the search to movies of the given genre (the genre
// parameter), such as "Romance". The indexer matches it against each
// movie's list of genres, so "Romance" matches a movie listed as "Comedy,
// Drama, Romance". g is sent as given and must not be empty or blank. Not
// every indexer supports it: it appears in the Newznab specification but not
// in nZEDb's, and an indexer that supports it lists genre in the
// supportedParams of movie-search in its capabilities (see Client.Caps and
// SearchCapability.Supports). Only Client.MovieSearch accepts it.
func WithGenre(g string) MovieSearchOption {
	return movieSearchOption(func(p *movieSearchParams) {
		p.genre = g
		p.genreSet = true
	})
}

// validate reports the first invalid parameter, wrapped in ErrInvalidOption.
func (p *movieSearchParams) validate() error {
	if err := p.commonParams.validate(); err != nil {
		return err
	}
	if err := p.ids.validate(); err != nil {
		return err
	}
	if p.genreSet && strings.TrimSpace(p.genre) == "" {
		return invalidOption("genre must not be empty or blank")
	}
	return nil
}

// MovieSearch runs the Newznab movie search function (t=movie), which
// searches the movie categories, matching on the movie's ID or a query, and
// returns the decoded feed. Items usually carry the movie's IMDb ID (see
// AttrIMDB), and with WithExtended or WithAttrs, details such as AttrIMDBTitle,
// AttrIMDBYear and AttrGenre.
//
// Every parameter is given as an option. Besides the CommonOption values
// such as WithQuery and WithLimit, MovieSearch accepts the movie ID options
// (WithIMDbID, WithTMDBID and WithTraktID) and WithGenre:
//
//	feed, err := client.MovieSearch(ctx,
//		newznab.WithIMDbID(63350),
//		newznab.WithCategories(2040),
//	)
//
// The indexer ANDs the parameters together, except the movie IDs, which it
// ORs with each other: given several movie IDs, it returns the releases that
// match any of them. A movie ID identifies the movie more reliably than a
// query. The IMDb ID is the only movie ID in the Newznab specification, so
// it is the one most indexers support; TMDB and Trakt IDs are common
// extensions. An indexer may answer a parameter it does not support with an
// empty feed rather than an error; Client.Caps lists the ones it supports
// (caps.Searching.MovieSearch.Supports("imdbid"), for example).
//
// Errors are reported as by Search: an invalid option is ErrInvalidOption,
// returned before any request is made; a Newznab error from the indexer is
// an *Error, whatever the HTTP status it comes with; any other non-2xx
// response is ErrUnexpectedStatus. Error messages never include the API key
// or the endpoint's password.
func (c *Client) MovieSearch(ctx context.Context, opts ...MovieSearchOption) (*RSS, error) {
	var p movieSearchParams
	for _, opt := range opts {
		opt.applyMovieSearch(&p)
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	return c.getFeed(ctx, c.movieSearchURL(&p))
}

// movieSearchURL returns the request URL for a movie search with parameters
// p.
func (c *Client) movieSearchURL(p *movieSearchParams) *url.URL {
	query := c.newQuery("movie")
	p.commonParams.encode(query)
	p.ids.encode(query)
	if p.genreSet {
		query.Set("genre", p.genre)
	}
	return c.requestURL(query)
}
