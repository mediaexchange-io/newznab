package newznab

import (
	"strconv"
	"strings"
	"time"
)

// Predefined newznab:attr names. Size and category are always present;
// the rest depend on the indexer, the search function and the extended
// parameter.
const (
	// All categories.
	AttrSize       = "size"       // size in bytes
	AttrCategory   = "category"   // numeric category ID; may repeat
	AttrGUID       = "guid"       // unique release GUID
	AttrFiles      = "files"      // number of files
	AttrPoster     = "poster"     // NNTP poster
	AttrGroup      = "group"      // NNTP group(s)
	AttrTeam       = "team"       // team doing the release
	AttrGrabs      = "grabs"      // number of times downloaded
	AttrPassword   = "password"   // see Password
	AttrComments   = "comments"   // number of comments
	AttrUsenetDate = "usenetdate" // date posted to Usenet (RFC 822)
	AttrInfo       = "info"       // URL of the .nfo file
	AttrYear       = "year"       // release year; for music, the album's year

	// TV.
	AttrSeason    = "season"
	AttrEpisode   = "episode"
	AttrTVDBID    = "tvdbid"    // TheTVDB show ID
	AttrTVMazeID  = "tvmazeid"  // TVMaze show ID
	AttrTMDBID    = "tmdbid"    // TMDB show (TV) ID; some indexers send it for movies too
	AttrIMDBID    = "imdbid"    // IMDb show ID, which may carry the "tt" prefix
	AttrTraktID   = "traktid"   // Trakt show ID; some indexers send it for movies too
	AttrRageID    = "rageid"    // TVRage show ID (TVRage closed in 2015)
	AttrTVRageID  = "tvrageid"  // TVRage show ID, as some indexers name it
	AttrTVTitle   = "tvtitle"   // show title
	AttrTVAirDate = "tvairdate" // episode air date (RFC 822)

	// TV and movies (audio, language and genre also apply to music).
	AttrVideo      = "video"      // video codec
	AttrAudio      = "audio"      // audio codec
	AttrResolution = "resolution" // video resolution
	AttrFramerate  = "framerate"  // video frame rate
	AttrLanguage   = "language"   // natural languages
	AttrSubs       = "subs"       // subtitle languages
	AttrGenre      = "genre"

	// Movies.
	AttrIMDB         = "imdb" // IMDb movie ID without the "tt" prefix, such as 0063350
	AttrIMDBScore    = "imdbscore"
	AttrIMDBTitle    = "imdbtitle"
	AttrIMDBTagline  = "imdbtagline"
	AttrIMDBPlot     = "imdbplot"
	AttrIMDBYear     = "imdbyear"
	AttrIMDBDirector = "imdbdirector"
	AttrIMDBActors   = "imdbactors"

	// Music.
	AttrArtist = "artist"
	AttrAlbum  = "album"
	AttrTracks = "tracks" // track listing, pipe-separated

	// Music and books.
	AttrPublisher = "publisher" // record label for music, publisher for books

	// Several media types.
	AttrCoverURL         = "coverurl"
	AttrBackdropCoverURL = "backdropcoverurl"
	AttrReview           = "review"

	// Books.
	AttrBookTitle   = "booktitle"   // the spec's book-search example names it "title"
	AttrPublishDate = "publishdate" // RFC 822
	AttrAuthor      = "author"
	AttrPages       = "pages"
)

// Password describes whether a release is password protected, as reported
// by the password attribute.
type Password int

// Password attribute values.
const (
	PasswordNone  Password = 0 // not password protected
	PasswordRar   Password = 1 // the RAR archive is password protected
	PasswordInner Password = 2 // an archive inside the release is password protected
)

// Attr returns the value of the first attribute with the given name and
// whether one was found.
func (it Item) Attr(name string) (string, bool) {
	for _, a := range it.Attrs {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// AttrValues returns the values of every attribute with the given name, in
// document order, or nil if there are none.
func (it Item) AttrValues(name string) []string {
	var values []string
	for _, a := range it.Attrs {
		if a.Name == name {
			values = append(values, a.Value)
		}
	}
	return values
}

// attrInt parses the first attribute with the given name as an integer.
func (it Item) attrInt(name string) (int64, bool) {
	v, ok := it.Attr(name)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// Size returns the release size in bytes from the size attribute. If the
// attribute is absent it falls back to the enclosure length when that is
// positive. ok is false when neither yields a size.
func (it Item) Size() (size int64, ok bool) {
	if _, present := it.Attr(AttrSize); present {
		return it.attrInt(AttrSize)
	}
	if it.Enclosure.Length > 0 {
		return it.Enclosure.Length, true
	}
	return 0, false
}

// CategoryIDs returns the numeric IDs of every category attribute. Values
// that are not integers are skipped.
func (it Item) CategoryIDs() []int {
	var ids []int
	for _, v := range it.AttrValues(AttrCategory) {
		if id, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// Grabs returns the number of times the release has been downloaded.
func (it Item) Grabs() (int, bool) {
	n, ok := it.attrInt(AttrGrabs)
	return int(n), ok
}

// Files returns the number of files in the release.
func (it Item) Files() (int, bool) {
	n, ok := it.attrInt(AttrFiles)
	return int(n), ok
}

// CommentCount returns the number of comments on the release.
func (it Item) CommentCount() (int, bool) {
	n, ok := it.attrInt(AttrComments)
	return int(n), ok
}

// Password returns the release's password protection status.
func (it Item) Password() (Password, bool) {
	n, ok := it.attrInt(AttrPassword)
	return Password(n), ok
}

// UsenetDate returns the date the release was posted to Usenet.
func (it Item) UsenetDate() (time.Time, bool) {
	v, ok := it.Attr(AttrUsenetDate)
	if !ok {
		return time.Time{}, false
	}
	t, err := parseDate(v)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}
