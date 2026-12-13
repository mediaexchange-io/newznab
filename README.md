[![Tests](https://github.com/mediaexchange-io/newznab/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/mediaexchange-io/newznab/actions/workflows/test.yml)
[![Coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/mediaexchange-io/newznab/badges/coverage.json)](https://github.com/mediaexchange-io/newznab/actions/workflows/test.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/mediaexchange-io/newznab.svg)](https://pkg.go.dev/github.com/mediaexchange-io/newznab)

# newznab

Client library for searching NZB indexers for content on Usenet.

## Features

* Every Newznab search function: general search (`Search`), TV (`TVSearch`),
  movies (`MovieSearch`), music (`MusicSearch`) and books (`BookSearch`).
* Search by show or movie ID: TheTVDB, TVMaze, TVRage, IMDb, TMDB and Trakt.
* Type-safe functional options: passing an option to a search that does not
  accept it is a compile error, and invalid values are rejected before any
  request is sent (`ErrInvalidOption`).
* Indexer capabilities (`Caps`): server info, limits, retention, supported
  search parameters, categories, genres and groups.
* NZB downloads (`Get`) streamed to any `io.Writer`, with the suggested
  filename, size and `X-DNZB-*` headers.
* Typed accessors for Newznab item attributes: release ID, size, categories,
  grabs, files, comments, password status and Usenet date.
* Typed errors: Newznab error codes as `*Error`, whatever HTTP status the
  indexer sends, plus sentinel errors for use with `errors.Is`.
* The API key never appears in returned errors.
* Tolerant of real-world indexers: lenient date and number parsing,
  Windows-1252 feeds, and `audio-search` as an alias for `music-search`.
* Context support on every request, and a pluggable `*http.Client`.
* A command-line demo (`cmd/newznab`) covering every function.

## Usage

```go
import "github.com/mediaexchange-io/newznab"

// Pass the full API endpoint URL, including its path, and your API key.
client, err := newznab.New("https://indexer.example/api", "your-api-key",
    newznab.WithHTTPClient(&http.Client{Timeout: 30 * time.Second}), // optional
)
if err != nil {
    // errors.Is(err, newznab.ErrInvalidEndpoint) or newznab.ErrMissingAPIKey
}

// Every search parameter is an option; leave out the ones you don't need.
feed, err := client.Search(ctx,
    newznab.WithQuery("linux iso"),
    newznab.WithCategories(4000),
    newznab.WithLimit(50),
)
var apiErr *newznab.Error
switch {
case errors.As(err, &apiErr):
    // The indexer rejected the request, e.g. apiErr.Code == newznab.ErrCodeIncorrectCredentials,
    // whatever the HTTP status it was sent with.
case err != nil:
    // errors.Is(err, newznab.ErrInvalidOption), newznab.ErrUnexpectedStatus,
    // or a network error. Errors never contain the API key.
}
for _, item := range feed.Channel.Items {
    fmt.Println(item.Title, item.Link)
}
```

To see what an indexer supports before searching, ask for its capabilities:

```go
caps, err := client.Caps(ctx)
if err != nil {
    // Errors are reported as for searches.
}
fmt.Println(caps.Server.Title, caps.Limits.Max, caps.Retention.Days)
if caps.Searching.TVSearch.Supports("tvdbid") {
    // The indexer's tv-search accepts TheTVDB IDs (WithTVDBID).
}
for _, cat := range caps.Categories {
    fmt.Println(cat.ID, cat.Name) // IDs for WithCategories
}
if cat, ok := caps.Category(5040); ok {
    fmt.Println(cat.Name) // a category or subcategory by ID
}
```

`SupportedParams` and `Supports` use the request's parameter names (such as
`tvdbid`, `ep` or `genre`), not the option names. Some indexers list the music
search as `audio-search` rather than `music-search`; `caps.Searching.Music()`
checks both. `caps.Genres` holds the genre IDs for `WithGenreIDs`, and
`caps.Groups` the group names for `WithGroups`.

TV searches work the same way, with options for the show, season and
episode. A show ID (from TheTVDB, TVMaze, TMDB, IMDb or Trakt) finds a show
more reliably than a query:

```go
feed, err := client.TVSearch(ctx,
    newznab.WithTVDBID(73739),
    newznab.WithSeason("3"),
    newznab.WithEpisode("2"),
)
for _, item := range feed.Channel.Items {
    season, _ := item.Attr(newznab.AttrSeason)
    episode, _ := item.Attr(newznab.AttrEpisode)
    fmt.Println(season, episode, item.Title)
}
```

Movie searches take a movie ID (from IMDb, TMDB or Trakt), and optionally a
genre:

```go
feed, err := client.MovieSearch(ctx,
    newznab.WithIMDbID(63350), // tt0063350
    newznab.WithCategories(2040),
)
for _, item := range feed.Channel.Items {
    imdb, _ := item.Attr(newznab.AttrIMDB)
    fmt.Println(imdb, item.Title)
}
```

Music searches take the artist, album, record label, track, year and genre
IDs (from the indexer's capabilities):

```go
feed, err := client.MusicSearch(ctx,
    newznab.WithArtist("Bob Smith"),
    newznab.WithAlbum("Groovy Tunes"),
    newznab.WithCategories(3000),
)
for _, item := range feed.Channel.Items {
    artist, _ := item.Attr(newznab.AttrArtist)
    fmt.Println(artist, item.Title)
}
```

Book searches take the title and author:

```go
feed, err := client.BookSearch(ctx,
    newznab.WithAuthor("Charles Dack"),
    newznab.WithCategories(7020),
)
for _, item := range feed.Channel.Items {
    author, _ := item.Attr(newznab.AttrAuthor)
    fmt.Println(author, item.Title)
}
```

To download the NZB of a search result, pass its ID to `Get`, which writes
the NZB to any `io.Writer`:

```go
id, ok := feed.Channel.Items[0].ID()
if !ok {
    // The item carries no release ID.
}
f, err := os.Create("release.nzb")
if err != nil {
    // ...
}
defer f.Close()
info, err := client.Get(ctx, id, f)
// Errors are reported as for searches. An empty ID is newznab.ErrMissingID,
// and a response that is neither an NZB nor a Newznab error, such as an HTML
// page, is newznab.ErrUnexpectedResponse. Nothing is written to f in either case.
fmt.Println(info.Filename, info.Size) // name suggested by the indexer, bytes written
```

`Get` always sends the request to the client's endpoint with the client's API
key; it does not follow the item's `Link`. `info.Header` holds the response
headers, including any `X-DNZB-*` headers the indexer sends.

Options:

| Function                     | Options                                                                                                                   |
|------------------------------|---------------------------------------------------------------------------------------------------------------------------|
| All                          | `WithQuery`, `WithCategories`, `WithAttrs`, `WithExtended`, `WithLimit`, `WithOffset`, `WithMaxAge`, `WithDeleteFromCart` |
| `Search`                     | `WithGroups`                                                                                                              |
| `TVSearch`                   | `WithTVDBID`, `WithTVMazeID`, `WithRageID`, `WithSeason`, `WithEpisode`                                                   |
| `TVSearch` and `MovieSearch` | `WithIMDbID`, `WithTMDBID`, `WithTraktID`                                                                                 |
| `MovieSearch`                | `WithGenre`                                                                                                               |
| `MusicSearch`                | `WithArtist`, `WithAlbum`, `WithLabel`, `WithTrack`, `WithYear`, `WithGenreIDs`                                           |
| `BookSearch`                 | `WithTitle`, `WithAuthor`                                                                                                 |

Passing an option to a function that does not accept it is a compile error.
Given several show or movie IDs, the indexer returns releases that match any
of them. Indexers differ in which IDs they support; check the
`supportedParams` of `tv-search`, `movie-search`, `music-search` (or
`audio-search`) and `book-search` in their capabilities (`Client.Caps`).
`WithIMDbID` takes the number without the `tt` prefix. TMDB and Trakt number
shows and movies separately, so pass a show's ID to `TVSearch` and a movie's
ID to `MovieSearch`. `WithRageID` is kept for indexers that still hold TVRage
IDs, but TVRage closed in 2015; prefer another show ID. `WithGenre` takes a
movie genre's name, while `WithGenreIDs` takes the numeric IDs of the
indexer's music genres.

## Command-line demo

`cmd/newznab` is a small command that demonstrates the library, with one
subcommand per function: `caps`, `search`, `tvsearch`, `moviesearch`,
`musicsearch`, `booksearch` and `get`. Each flag maps to one option; flags
left out are not sent.

```sh
go install github.com/mediaexchange-io/newznab/cmd/newznab@latest

export NEWZNAB_URL=https://indexer.example/api NEWZNAB_APIKEY=your-api-key
newznab caps
newznab tvsearch -tvdbid 73739 -season 1 -ep 2
newznab moviesearch -imdbid tt0133093 -cat 2040
newznab get 1a2b3c4d5e6f708192a3b4c5d6e7f809
```

`get` saves the NZB in the current directory as `<title>.nzb`, using the title
recorded in the NZB (or `-title` if given), and never overwrites an existing
file. `caps` prints the indexer's search functions and their parameters, its
limits, and its categories, genres and groups. Run `newznab <command> -h` to
list a command's flags.

## Contributing

 1.  Fork it
 2.  Create a feature branch (`git checkout -b new-feature`)
 3.  Commit changes (`git commit -am "Added new feature xyz"`)
 4.  Push the branch (`git push origin new-feature`)
 5.  Create a new pull request.

## Maintainers

* [MediaExchange.io](http://github.com/mediaexchange-io)

## License

Copyright 2026 MediaExchange.io

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
