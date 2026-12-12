// Package newznab is a client for Newznab-compatible Usenet indexers.
//
// Create a [Client] with [New], giving the indexer's full API endpoint URL
// (such as https://indexer.example/api) and your API key. Options such as
// [WithHTTPClient] configure the client.
//
// [Client.Search] runs the search function, [Client.TVSearch] the TV search
// function, [Client.MovieSearch] the movie search function,
// [Client.MusicSearch] the music search function and [Client.BookSearch] the
// book search function. Their parameters are given as options; leave out the
// ones you do not need.
// Options every function accepts, such as [WithQuery], [WithCategories] and
// [WithLimit], are [CommonOption] values. The ID options TVSearch and
// MovieSearch share ([WithIMDbID], [WithTMDBID] and [WithTraktID]) are
// [IDOption] values. Options specific to one function are typed so the
// compiler rejects them elsewhere: [WithGroups] is a [SearchOption] for Search
// only; the other show ID options ([WithTVDBID], [WithTVMazeID] and
// [WithRageID]), [WithSeason] and [WithEpisode] are [TVSearchOption] values for
// TVSearch only; [WithGenre] is a [MovieSearchOption] for MovieSearch only;
// [WithArtist], [WithAlbum], [WithLabel], [WithTrack], [WithYear] and
// [WithGenreIDs] are [MusicSearchOption] values for MusicSearch only; and
// [WithTitle] and [WithAuthor] are [BookSearchOption] values for BookSearch
// only.
//
// [Client.Caps] runs the capabilities function, which describes the indexer:
// which search functions it offers and the parameters each accepts
// ([SearchCapability.Supports]), its limits and retention, and the IDs of
// its categories, groups and genres to pass to [WithCategories],
// [WithGroups] and [WithGenreIDs]. Use [DecodeCaps] to parse a capabilities
// document read some other way.
//
// [Client.Get] runs the get function, which downloads the NZB of a release
// and writes it to an [io.Writer]. It takes the release's ID (its GUID);
// [Item.ID] returns the ID of a search result. Get reports an empty ID as
// [ErrMissingID], and a response that is neither an NZB nor a Newznab error
// as [ErrUnexpectedResponse].
//
// Every Newznab search function (search, tvsearch, movie, music, book,
// details, ...) returns an RSS 2.0 feed extended with elements from the
// Newznab namespace (see [NamespaceNewznab]). Use [Decode] to parse such a
// feed into an [RSS] value. Release metadata is carried as newznab:attr
// name/value pairs on each [Item]; the Attr* constants name the predefined
// attributes, and Item provides typed accessors for the common ones.
//
// Newznab reports API errors with an HTTP 200 status and an <error> root
// element instead of <rss>. Decode detects this and returns an [*Error],
// which can be inspected with errors.As. Some indexers and proxies send the
// <error> document with a 4xx or 5xx status instead; the Client returns
// those as [*Error] too.
//
// API reference: https://inhies.github.io/Newznab-API/
package newznab
