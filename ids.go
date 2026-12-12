package newznab

import (
	"fmt"
	"net/url"
)

// IDOption sets a media ID parameter that several search functions share:
// WithIMDbID, WithTMDBID and WithTraktID. It can be passed to Client.TVSearch
// as a TVSearchOption and to Client.MovieSearch as a MovieSearchOption.
type IDOption func(*mediaIDs)

func (o IDOption) applyTVSearch(p *tvSearchParams)       { o(&p.ids) }
func (o IDOption) applyMovieSearch(p *movieSearchParams) { o(&p.ids) }

// idKind identifies a media ID parameter of a search.
type idKind int

const (
	idTVDB idKind = iota
	idTVMaze
	idTMDB
	idIMDb
	idTrakt
	idRage
	numIDKinds
)

// idParams describes each media ID parameter: its name in the query, the
// database it comes from (for error messages), and the minimum number of
// digits it is sent with, padded with leading zeros.
var idParams = [numIDKinds]struct {
	param  string
	source string
	digits int
}{
	idTVDB:   {"tvdbid", "TVDB", 0},
	idTVMaze: {"tvmazeid", "TVMaze", 0},
	idTMDB:   {"tmdbid", "TMDB", 0},
	idIMDb:   {"imdbid", "IMDb", 7},
	idTrakt:  {"traktid", "Trakt", 0},
	idRage:   {"rid", "TVRage", 0},
}

// mediaID is the value of a media ID parameter. It is sent only when set.
type mediaID struct {
	id  int
	set bool
}

// mediaIDs holds the media ID parameters of a search, indexed by idKind.
// Each search function accepts only the options for the kinds it supports.
type mediaIDs [numIDKinds]mediaID

// set sets the ID of the given kind.
func (ids *mediaIDs) set(kind idKind, id int) {
	ids[kind] = mediaID{id: id, set: true}
}

// validate reports the first ID that is not positive, wrapped in
// ErrInvalidOption.
func (ids *mediaIDs) validate() error {
	for kind, v := range ids {
		if v.set && v.id <= 0 {
			return invalidOption("%s ID %d is not positive", idParams[kind].source, v.id)
		}
	}
	return nil
}

// encode sets the query parameters for the IDs that are set.
func (ids *mediaIDs) encode(query url.Values) {
	for kind, v := range ids {
		if v.set {
			param := idParams[kind]
			query.Set(param.param, fmt.Sprintf("%0*d", param.digits, v.id))
		}
	}
}

// withID returns an option that sets the ID of the given kind.
func withID(kind idKind, id int) IDOption {
	return func(ids *mediaIDs) { ids.set(kind, id) }
}

// WithIMDbID restricts the search to the show or movie with the given IMDb ID
// (the imdbid parameter). id is the number of the IMDb title ID, without the
// "tt" prefix: 944947 for the show tt0944947, or 63350 for the movie
// tt0063350. It must be positive. It is sent as in the Newznab
// specification, as digits without the prefix, padded with leading zeros to
// at least seven digits, such as 0944947. It is the only ID parameter of the
// movie search in the specification, so it is the movie ID most indexers
// support. See Client.TVSearch and Client.MovieSearch for how IDs combine.
func WithIMDbID(id int) IDOption { return withID(idIMDb, id) }

// WithTMDBID restricts the search to the show or movie with the given TMDB
// (The Movie Database) ID (the tmdbid parameter). TMDB numbers TV shows and
// movies separately: give Client.TVSearch a show's TV ID, such as 1399, and
// Client.MovieSearch a movie's ID, such as 603. id must be positive. See
// Client.TVSearch and Client.MovieSearch for how IDs combine.
func WithTMDBID(id int) IDOption { return withID(idTMDB, id) }

// WithTraktID restricts the search to the show or movie with the given Trakt
// ID (the traktid parameter). Trakt numbers shows and movies separately:
// give Client.TVSearch a show's ID, such as 1390, and Client.MovieSearch a
// movie's ID, such as 481. id must be positive. See Client.TVSearch and
// Client.MovieSearch for how IDs combine.
func WithTraktID(id int) IDOption { return withID(idTrakt, id) }
