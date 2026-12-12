package newznab

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// TVSearchOption sets a parameter of Client.TVSearch. The options that
// TVSearch shares with other search functions are CommonOption values; the
// show ID options (WithTVDBID, WithTVMazeID, WithTMDBID, WithIMDbID,
// WithTraktID and WithRageID), WithSeason and WithEpisode are specific to
// TVSearch. Options are applied in order. Options that take a single value
// replace the value of an earlier option of the same kind; options that take
// a list add to it.
type TVSearchOption interface {
	applyTVSearch(*tvSearchParams)
}

// tvSearchOption sets a parameter that only Client.TVSearch accepts.
type tvSearchOption func(*tvSearchParams)

func (o tvSearchOption) applyTVSearch(p *tvSearchParams) { o(p) }

// showIDKind identifies a show ID parameter of a TV search.
type showIDKind int

const (
	showTVDB showIDKind = iota
	showTVMaze
	showTMDB
	showIMDb
	showTrakt
	showRage
	numShowIDKinds
)

// showIDParams describes each show ID parameter: its name in the query, the
// database it comes from (for error messages), and the minimum number of
// digits it is sent with, padded with leading zeros.
var showIDParams = [numShowIDKinds]struct {
	param  string
	source string
	digits int
}{
	showTVDB:   {"tvdbid", "TVDB", 0},
	showTVMaze: {"tvmazeid", "TVMaze", 0},
	showTMDB:   {"tmdbid", "TMDB", 0},
	showIMDb:   {"imdbid", "IMDb", 7},
	showTrakt:  {"traktid", "Trakt", 0},
	showRage:   {"rid", "TVRage", 0},
}

// showID is the value of a show ID parameter. It is sent only when set.
type showID struct {
	id  int
	set bool
}

// tvSearchParams holds the parameters of a t=tvsearch request. The TV
// parameters are sent only when set.
type tvSearchParams struct {
	commonParams
	showIDs    [numShowIDKinds]showID
	season     string
	seasonSet  bool
	episode    string
	episodeSet bool
}

// withShowID returns an option that sets the show ID of the given kind.
func withShowID(kind showIDKind, id int) TVSearchOption {
	return tvSearchOption(func(p *tvSearchParams) {
		p.showIDs[kind] = showID{id: id, set: true}
	})
}

// WithTVDBID restricts the search to the show with the given TheTVDB ID (the
// tvdbid parameter), such as 73739. id must be positive. It is the show ID
// most indexers support; see Client.TVSearch for how show IDs combine. Only
// Client.TVSearch accepts it.
func WithTVDBID(id int) TVSearchOption { return withShowID(showTVDB, id) }

// WithTVMazeID restricts the search to the show with the given TVMaze ID (the
// tvmazeid parameter), such as 73. id must be positive. See Client.TVSearch
// for how show IDs combine. Only Client.TVSearch accepts it.
func WithTVMazeID(id int) TVSearchOption { return withShowID(showTVMaze, id) }

// WithTMDBID restricts the search to the show with the given TMDB (The Movie
// Database) TV ID (the tmdbid parameter), such as 1399. TMDB numbers TV shows
// and movies separately, so this must be the show's TV ID. id must be
// positive. See Client.TVSearch for how show IDs combine. Only
// Client.TVSearch accepts it.
func WithTMDBID(id int) TVSearchOption { return withShowID(showTMDB, id) }

// WithIMDbID restricts the search to the show with the given IMDb ID (the
// imdbid parameter). id is the number of the show's IMDb title ID, without
// the "tt" prefix: 944947 for tt0944947. It must be positive. It is sent as
// in the Newznab specification, as digits without the prefix, padded with
// leading zeros to at least seven digits, such as 0944947. See
// Client.TVSearch for how show IDs combine. Only Client.TVSearch accepts it.
func WithIMDbID(id int) TVSearchOption { return withShowID(showIMDb, id) }

// WithTraktID restricts the search to the show with the given Trakt ID (the
// traktid parameter), such as 1390. id must be positive. See Client.TVSearch
// for how show IDs combine. Only Client.TVSearch accepts it.
func WithTraktID(id int) TVSearchOption { return withShowID(showTrakt, id) }

// WithRageID restricts the search to the show with the given TVRage ID (the
// rid parameter). id must be positive. TVRage closed in 2015, so its IDs
// exist only for shows it listed by then; prefer another show ID, such as
// WithTVDBID. The rid parameter remains part of the API, and indexers that
// keep TVRage IDs still accept it. See Client.TVSearch for how show IDs
// combine. Only Client.TVSearch accepts it.
func WithRageID(id int) TVSearchOption { return withShowID(showRage, id) }

// WithSeason restricts the search to the given season of a show (the season
// parameter). The API takes the season as a string, such as "13" or "S13";
// for a daily show, indexers commonly take the year, such as "2016". Many
// indexers file specials as season "0". s is sent as given and must not be
// empty or blank. Only Client.TVSearch accepts it.
func WithSeason(s string) TVSearchOption {
	return tvSearchOption(func(p *tvSearchParams) {
		p.season = s
		p.seasonSet = true
	})
}

// WithEpisode restricts the search to the given episode of a season (the ep
// parameter). It must be given with WithSeason, since indexers ignore an
// episode without a season and would return every episode of the show
// instead. The API takes the episode as a string, such as "10" or "E10"; for
// a daily show, indexers commonly take the month and day, such as "08/14". s
// is sent as given and must not be empty or blank. Only Client.TVSearch
// accepts it.
func WithEpisode(s string) TVSearchOption {
	return tvSearchOption(func(p *tvSearchParams) {
		p.episode = s
		p.episodeSet = true
	})
}

// validate reports the first invalid parameter, wrapped in ErrInvalidOption.
func (p *tvSearchParams) validate() error {
	if err := p.commonParams.validate(); err != nil {
		return err
	}
	for kind, v := range p.showIDs {
		if v.set && v.id <= 0 {
			return invalidOption("%s ID %d is not positive", showIDParams[kind].source, v.id)
		}
	}
	switch {
	case p.seasonSet && strings.TrimSpace(p.season) == "":
		return invalidOption("season must not be empty or blank")
	case p.episodeSet && strings.TrimSpace(p.episode) == "":
		return invalidOption("episode must not be empty or blank")
	case p.episodeSet && !p.seasonSet:
		return invalidOption("episode requires a season")
	}
	return nil
}

// TVSearch runs the Newznab TV search function (t=tvsearch), which searches
// the TV categories, matching on show, season and episode, and returns the
// decoded feed. Items usually carry the season and episode attributes (see
// AttrSeason and AttrEpisode).
//
// Every parameter is given as an option. Besides the CommonOption values
// such as WithQuery and WithLimit, TVSearch accepts the show ID options
// (WithTVDBID, WithTVMazeID, WithTMDBID, WithIMDbID, WithTraktID and
// WithRageID), WithSeason and WithEpisode:
//
//	feed, err := client.TVSearch(ctx,
//		newznab.WithTVDBID(73739),
//		newznab.WithSeason("3"),
//		newznab.WithEpisode("2"),
//	)
//
// The indexer ANDs the parameters together, except the show IDs, which it
// ORs with each other: given several show IDs, it returns the releases that
// match any of them. A show ID identifies the show more reliably than a
// query. Not every indexer supports every show ID, and an indexer may
// answer a parameter it does not support with an empty feed rather than an
// error; its capabilities (the supportedParams of tv-search) list the ones
// it supports.
//
// Errors are reported as by Search: an invalid option is ErrInvalidOption,
// returned before any request is made; a Newznab error from the indexer is
// an *Error, whatever the HTTP status it comes with; any other non-2xx
// response is ErrUnexpectedStatus. Error messages never include the API key
// or the endpoint's password.
func (c *Client) TVSearch(ctx context.Context, opts ...TVSearchOption) (*RSS, error) {
	var p tvSearchParams
	for _, opt := range opts {
		opt.applyTVSearch(&p)
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	return c.get(ctx, c.tvSearchURL(&p))
}

// tvSearchURL returns the request URL for a TV search with parameters p.
func (c *Client) tvSearchURL(p *tvSearchParams) *url.URL {
	query := c.newQuery("tvsearch")
	p.commonParams.encode(query)
	for kind, v := range p.showIDs {
		if v.set {
			param := showIDParams[kind]
			query.Set(param.param, fmt.Sprintf("%0*d", param.digits, v.id))
		}
	}
	if p.seasonSet {
		query.Set("season", p.season)
	}
	if p.episodeSet {
		query.Set("ep", p.episode)
	}
	return c.requestURL(query)
}
