// Package newznab is a client for Newznab-compatible Usenet indexers.
//
// Create a [Client] with [New], giving the indexer's full API endpoint URL
// (such as https://indexer.example/api) and your API key. Options such as
// [WithHTTPClient] configure the client.
//
// [Client.Search] runs the search function and [Client.TVSearch] the TV
// search function. Their parameters are given as options; leave out the ones
// you do not need. Options both functions accept, such as [WithQuery],
// [WithCategories] and [WithLimit], are [CommonOption] values. Options
// specific to one function are typed so the compiler rejects them elsewhere:
// [WithGroups] is a [SearchOption] for Search only, and the show ID options
// ([WithTVDBID], [WithTVMazeID], [WithTMDBID], [WithIMDbID], [WithTraktID] and
// [WithRageID]), [WithSeason] and [WithEpisode] are [TVSearchOption] values for
// TVSearch only.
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
