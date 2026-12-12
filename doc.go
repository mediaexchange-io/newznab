// Package newznab is a client for Newznab-compatible Usenet indexers.
//
// Create a [Client] with [New], giving the indexer's full API endpoint URL
// (such as https://indexer.example/api) and your API key. Options such as
// [WithHTTPClient] configure the client.
//
// [Client.Search] runs the search function. Its parameters are given as
// [SearchOption] values, such as [WithQuery], [WithCategories] and
// [WithLimit]; leave out the ones you do not need.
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
