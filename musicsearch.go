package newznab

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// MusicSearchOption sets a parameter of Client.MusicSearch. The options that
// MusicSearch shares with other search functions are CommonOption values;
// WithArtist, WithAlbum, WithLabel, WithTrack, WithYear and WithGenreIDs are
// specific to MusicSearch. Options are applied in order. Options that take a
// single value replace the value of an earlier option of the same kind;
// options that take a list add to it.
type MusicSearchOption interface {
	applyMusicSearch(*musicSearchParams)
}

// musicSearchOption sets a parameter that only Client.MusicSearch accepts.
type musicSearchOption func(*musicSearchParams)

func (o musicSearchOption) applyMusicSearch(p *musicSearchParams) { o(p) }

// textParam is the value of a free-text search parameter. It is sent only
// when set.
type textParam struct {
	value string
	set   bool
}

// validate reports an empty or blank value, wrapped in ErrInvalidOption.
// name names the parameter in the error message.
func (t textParam) validate(name string) error {
	if t.set && strings.TrimSpace(t.value) == "" {
		return invalidOption("%s must not be empty or blank", name)
	}
	return nil
}

// encode sets the query parameter param to the value, if it is set.
func (t textParam) encode(query url.Values, param string) {
	if t.set {
		query.Set(param, t.value)
	}
}

// musicSearchParams holds the parameters of a t=music request. The music
// parameters are sent only when set.
type musicSearchParams struct {
	commonParams
	artist  textParam
	album   textParam
	label   textParam
	track   textParam
	year    int
	yearSet bool
	genres  []int
}

// WithArtist restricts the search to releases by the given artist (the
// artist parameter), such as "Bob Smith". The indexer matches it
// case-insensitively. s is sent as given and must not be empty or blank.
// Only Client.MusicSearch accepts it.
func WithArtist(s string) MusicSearchOption {
	return musicSearchOption(func(p *musicSearchParams) {
		p.artist = textParam{value: s, set: true}
	})
}

// WithAlbum restricts the search to releases of the given album (the album
// parameter), such as "Groovy Tunes". The indexer matches it
// case-insensitively. s is sent as given and must not be empty or blank.
// Only Client.MusicSearch accepts it.
func WithAlbum(s string) MusicSearchOption {
	return musicSearchOption(func(p *musicSearchParams) {
		p.album = textParam{value: s, set: true}
	})
}

// WithLabel restricts the search to releases from the given record label
// (the label parameter), such as "Epic Music". Items report the label in the
// publisher attribute (see AttrPublisher). The indexer matches it
// case-insensitively. s is sent as given and must not be empty or blank.
// Only Client.MusicSearch accepts it.
func WithLabel(s string) MusicSearchOption {
	return musicSearchOption(func(p *musicSearchParams) {
		p.label = textParam{value: s, set: true}
	})
}

// WithTrack restricts the search to releases that contain the given track
// (the track parameter). The indexer matches it case-insensitively against
// the release's track listing (see AttrTracks). s is sent as given and must
// not be empty or blank. Only Client.MusicSearch accepts it.
func WithTrack(s string) MusicSearchOption {
	return musicSearchOption(func(p *musicSearchParams) {
		p.track = textParam{value: s, set: true}
	})
}

// WithYear restricts the search to music released in the given year (the
// year parameter), such as 2011. The API takes a four-digit year, so y must
// be from 1000 to 9999. Only Client.MusicSearch accepts it.
func WithYear(y int) MusicSearchOption {
	return musicSearchOption(func(p *musicSearchParams) {
		p.year = y
		p.yearSet = true
	})
}

// WithGenreIDs restricts the search to music of the given genres (the genre
// parameter). A release matches if it is in any of them. Unlike the movie
// search's WithGenre, which takes a genre's name, the music search takes the
// numeric IDs of the indexer's music genres, which it lists in its
// capabilities. IDs must be positive. Only Client.MusicSearch accepts it.
func WithGenreIDs(ids ...int) MusicSearchOption {
	return musicSearchOption(func(p *musicSearchParams) {
		p.genres = append(p.genres, ids...)
	})
}

// validate reports the first invalid parameter, wrapped in ErrInvalidOption.
func (p *musicSearchParams) validate() error {
	if err := p.commonParams.validate(); err != nil {
		return err
	}
	for _, text := range []struct {
		name  string
		param textParam
	}{
		{"artist", p.artist},
		{"album", p.album},
		{"label", p.label},
		{"track", p.track},
	} {
		if err := text.param.validate(text.name); err != nil {
			return err
		}
	}
	if p.yearSet && (p.year < 1000 || p.year > 9999) {
		return invalidOption("year %d is not a four-digit year", p.year)
	}
	for _, id := range p.genres {
		if id <= 0 {
			return invalidOption("genre ID %d is not positive", id)
		}
	}
	return nil
}

// MusicSearch runs the Newznab music search function (t=music), which
// searches the audio categories (3000 and its subcategories, such as 3010 for
// MP3 and 3040 for lossless), matching on the artist, album, label, track,
// year and genre, and returns the decoded feed. With WithExtended or
// WithAttrs, items carry details such as AttrArtist, AttrAlbum,
// AttrPublisher (the record label), AttrYear, AttrGenre, AttrTracks and
// AttrCoverURL.
//
// Every parameter is given as an option. Besides the CommonOption values
// such as WithCategories and WithLimit, MusicSearch accepts WithArtist,
// WithAlbum, WithLabel, WithTrack, WithYear and WithGenreIDs:
//
//	feed, err := client.MusicSearch(ctx,
//		newznab.WithArtist("Bob Smith"),
//		newznab.WithAlbum("Groovy Tunes"),
//		newznab.WithCategories(3000),
//	)
//
// The indexer ANDs the parameters together. The Newznab specification does
// not list the query (WithQuery) among the music search's parameters, but
// many indexers accept it. An indexer may answer a parameter it does not
// support with an empty feed rather than an error; its capabilities (the
// supportedParams of music-search, or audio-search on some indexers) list the
// ones it supports.
//
// Errors are reported as by Search: an invalid option is ErrInvalidOption,
// returned before any request is made; a Newznab error from the indexer is
// an *Error, whatever the HTTP status it comes with; any other non-2xx
// response is ErrUnexpectedStatus. Error messages never include the API key
// or the endpoint's password.
func (c *Client) MusicSearch(ctx context.Context, opts ...MusicSearchOption) (*RSS, error) {
	var p musicSearchParams
	for _, opt := range opts {
		opt.applyMusicSearch(&p)
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	return c.get(ctx, c.musicSearchURL(&p))
}

// musicSearchURL returns the request URL for a music search with parameters
// p.
func (c *Client) musicSearchURL(p *musicSearchParams) *url.URL {
	query := c.newQuery("music")
	p.commonParams.encode(query)
	p.artist.encode(query, "artist")
	p.album.encode(query, "album")
	p.label.encode(query, "label")
	p.track.encode(query, "track")
	if p.yearSet {
		query.Set("year", strconv.Itoa(p.year))
	}
	if len(p.genres) > 0 {
		ids := make([]string, len(p.genres))
		for i, id := range p.genres {
			ids[i] = strconv.Itoa(id)
		}
		query.Set("genre", strings.Join(ids, ","))
	}
	return c.requestURL(query)
}
