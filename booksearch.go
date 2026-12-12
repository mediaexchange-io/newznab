package newznab

import (
	"context"
	"net/url"
)

// BookSearchOption sets a parameter of Client.BookSearch. The options that
// BookSearch shares with other search functions are CommonOption values;
// WithTitle and WithAuthor are specific to BookSearch. Options are applied
// in order. Options that take a single value replace the value of an earlier
// option of the same kind; options that take a list add to it.
type BookSearchOption interface {
	applyBookSearch(*bookSearchParams)
}

// bookSearchOption sets a parameter that only Client.BookSearch accepts.
type bookSearchOption func(*bookSearchParams)

func (o bookSearchOption) applyBookSearch(p *bookSearchParams) { o(p) }

// bookSearchParams holds the parameters of a t=book request. The book
// parameters are sent only when set.
type bookSearchParams struct {
	commonParams
	title  textParam
	author textParam
}

// WithTitle restricts the search to releases of the given book title (the
// title parameter), such as "Weather and Folk Lore of Peterborough and
// District". Items report the title in the booktitle attribute (see
// AttrBookTitle). The indexer matches it case-insensitively. s is sent as
// given and must not be empty or blank. Only Client.BookSearch accepts it.
func WithTitle(s string) BookSearchOption {
	return bookSearchOption(func(p *bookSearchParams) {
		p.title = textParam{value: s, set: true}
	})
}

// WithAuthor restricts the search to releases of books by the given author
// (the author parameter), such as "Charles Dack". Items report the author in
// the author attribute (see AttrAuthor). The indexer matches it
// case-insensitively. s is sent as given and must not be empty or blank.
// Only Client.BookSearch accepts it.
func WithAuthor(s string) BookSearchOption {
	return bookSearchOption(func(p *bookSearchParams) {
		p.author = textParam{value: s, set: true}
	})
}

// validate reports the first invalid parameter, wrapped in ErrInvalidOption.
func (p *bookSearchParams) validate() error {
	if err := p.commonParams.validate(); err != nil {
		return err
	}
	if err := p.title.validate("title"); err != nil {
		return err
	}
	return p.author.validate("author")
}

// BookSearch runs the Newznab book search function (t=book), which searches
// the book categories (7000 and its subcategories, such as 7010 for
// magazines, 7020 for ebooks and 7030 for comics), matching on the title and
// author, and returns the decoded feed. With WithExtended or WithAttrs,
// items carry details such as AttrBookTitle, AttrAuthor, AttrPublisher,
// AttrPublishDate, AttrPages, AttrReview and AttrCoverURL.
//
// Every parameter is given as an option. Besides the CommonOption values
// such as WithCategories and WithLimit, BookSearch accepts WithTitle and
// WithAuthor:
//
//	feed, err := client.BookSearch(ctx,
//		newznab.WithAuthor("Charles Dack"),
//		newznab.WithCategories(7020),
//	)
//
// The indexer ANDs the parameters together. The Newznab specification does
// not list the query (WithQuery) or the categories (WithCategories) among
// the book search's parameters, but many indexers accept them. An indexer
// may answer a parameter it does not support with an empty feed rather than
// an error; Client.Caps lists the ones it supports
// (caps.Searching.BookSearch.Supports("author"), for example).
//
// Errors are reported as by Search: an invalid option is ErrInvalidOption,
// returned before any request is made; a Newznab error from the indexer is
// an *Error, whatever the HTTP status it comes with; any other non-2xx
// response is ErrUnexpectedStatus. Error messages never include the API key
// or the endpoint's password.
func (c *Client) BookSearch(ctx context.Context, opts ...BookSearchOption) (*RSS, error) {
	var p bookSearchParams
	for _, opt := range opts {
		opt.applyBookSearch(&p)
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	return c.getFeed(ctx, c.bookSearchURL(&p))
}

// bookSearchURL returns the request URL for a book search with parameters p.
func (c *Client) bookSearchURL(p *bookSearchParams) *url.URL {
	query := c.newQuery("book")
	p.commonParams.encode(query)
	p.title.encode(query, "title")
	p.author.encode(query, "author")
	return c.requestURL(query)
}
