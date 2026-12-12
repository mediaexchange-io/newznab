package newznab

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Errors returned by Search. They are wrapped with details, so test for them
// with errors.Is.
var (
	// ErrInvalidOption reports a search option with an invalid value, such
	// as a negative limit. Search returns it without contacting the indexer.
	ErrInvalidOption = errors.New("newznab: invalid option")

	// ErrUnexpectedStatus reports an HTTP response with a status other than
	// 2xx whose body is not a Newznab error. Newznab reports its own errors
	// as an <error> document (see Error), which Search returns as *Error
	// whatever the status, so this usually comes from a proxy or a
	// misconfigured endpoint.
	ErrUnexpectedStatus = errors.New("newznab: unexpected HTTP status")
)

// SearchOption sets a parameter of a search. Pass options to Client.Search;
// they are applied in order. Options that take a single value replace the
// value of an earlier option of the same kind; options that take a list add
// to it.
type SearchOption func(*searchParams)

// searchParams holds the parameters of a t=search request. Zero values mean
// "not sent", leaving the indexer's default in effect.
type searchParams struct {
	query      string
	querySet   bool
	categories []int
	groups     []string
	attrs      []string
	extended   bool
	limit      int
	offset     int
	maxAge     int
	delete     bool
}

// WithQuery sets the search terms (the q parameter). The indexer matches
// them case-insensitively. q must not be empty or blank: to list everything
// in some categories, leave WithQuery out.
func WithQuery(q string) SearchOption {
	return func(p *searchParams) {
		p.query = q
		p.querySet = true
	}
}

// WithCategories restricts the search to the given category IDs, such as
// 5040 (TV > HD). A release matches if it is in any of them. Category IDs
// must be positive. The indexer skips IDs it does not support.
func WithCategories(ids ...int) SearchOption {
	return func(p *searchParams) {
		p.categories = append(p.categories, ids...)
	}
}

// WithGroups restricts the search to the given Usenet groups, such as
// alt.binaries.teevee. Group names must not be blank or contain commas.
func WithGroups(groups ...string) SearchOption {
	return func(p *searchParams) {
		p.groups = append(p.groups, groups...)
	}
}

// WithAttrs asks for the given extended attributes on each item, in addition
// to the indexer's default set. Use the Attr* constants, such as AttrGrabs.
// Names must not be blank or contain commas. The indexer ignores WithAttrs
// when WithExtended is given.
func WithAttrs(names ...string) SearchOption {
	return func(p *searchParams) {
		p.attrs = append(p.attrs, names...)
	}
}

// WithExtended asks for every extended attribute the indexer has for each
// item.
func WithExtended() SearchOption {
	return func(p *searchParams) {
		p.extended = true
	}
}

// WithLimit sets the maximum number of items to return. n must not be
// negative; 0 leaves the indexer's default (see its caps) in effect. Indexers
// cap the limit at a maximum of their own.
func WithLimit(n int) SearchOption {
	return func(p *searchParams) {
		p.limit = n
	}
}

// WithOffset skips the first n matches, for paging through results with
// WithLimit. n must not be negative. The feed's Channel.Response reports the
// offset and the total number of matches.
func WithOffset(n int) SearchOption {
	return func(p *searchParams) {
		p.offset = n
	}
}

// WithMaxAge restricts the search to releases posted to Usenet in the last
// days days. days must not be negative; 0 means no restriction.
func WithMaxAge(days int) SearchOption {
	return func(p *searchParams) {
		p.maxAge = days
	}
}

// WithDeleteFromCart asks the indexer to remove each item from the user's
// cart when it is downloaded.
func WithDeleteFromCart() SearchOption {
	return func(p *searchParams) {
		p.delete = true
	}
}

// validate reports the first invalid parameter, wrapped in ErrInvalidOption.
func (p *searchParams) validate() error {
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", ErrInvalidOption, fmt.Sprintf(format, args...))
	}
	if p.querySet && strings.TrimSpace(p.query) == "" {
		return invalid("query must not be empty or blank")
	}
	for _, id := range p.categories {
		if id <= 0 {
			return invalid("category %d is not positive", id)
		}
	}
	if err := validateList("group", p.groups); err != nil {
		return err
	}
	if err := validateList("attribute", p.attrs); err != nil {
		return err
	}
	switch {
	case p.limit < 0:
		return invalid("limit %d is negative", p.limit)
	case p.offset < 0:
		return invalid("offset %d is negative", p.offset)
	case p.maxAge < 0:
		return invalid("max age %d is negative", p.maxAge)
	}
	return nil
}

// validateList checks names sent as a comma-separated list: each must be
// non-blank and must not contain a comma, which would split it.
func validateList(kind string, names []string) error {
	for _, name := range names {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%w: %s name must not be empty or blank", ErrInvalidOption, kind)
		}
		if strings.Contains(name, ",") {
			return fmt.Errorf("%w: %s name %q contains a comma", ErrInvalidOption, kind, name)
		}
	}
	return nil
}

// Search runs the Newznab search function (t=search), which searches all
// releases regardless of category-specific metadata, and returns the
// decoded feed.
//
// Every parameter is given as an option. With no options the indexer returns
// its most recent releases; WithQuery sets the search terms:
//
//	feed, err := client.Search(ctx,
//		newznab.WithQuery("linux iso"),
//		newznab.WithCategories(4000),
//		newznab.WithLimit(50),
//	)
//
// An invalid option is reported as ErrInvalidOption before any request is
// made. If the indexer answers with a Newznab error, such as a wrong API key,
// Search returns an *Error, even when the error comes with a non-2xx HTTP
// status, as some indexers and proxies send it. Any other non-2xx response
// is reported as ErrUnexpectedStatus. Error messages never include the API
// key or the endpoint's password.
func (c *Client) Search(ctx context.Context, opts ...SearchOption) (*RSS, error) {
	var p searchParams
	for _, opt := range opts {
		opt(&p)
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	return c.get(ctx, c.searchURL(&p))
}

// searchURL returns the request URL for a search with parameters p.
func (c *Client) searchURL(p *searchParams) *url.URL {
	u := *c.endpoint
	query := u.Query()
	query.Set("t", "search")
	query.Set("apikey", c.apiKey)
	// Decode parses only XML.
	query.Set("o", "xml")
	if p.querySet {
		query.Set("q", p.query)
	}
	if len(p.categories) > 0 {
		ids := make([]string, len(p.categories))
		for i, id := range p.categories {
			ids[i] = strconv.Itoa(id)
		}
		query.Set("cat", strings.Join(ids, ","))
	}
	if len(p.groups) > 0 {
		query.Set("group", strings.Join(p.groups, ","))
	}
	if len(p.attrs) > 0 {
		query.Set("attrs", strings.Join(p.attrs, ","))
	}
	if p.extended {
		query.Set("extended", "1")
	}
	if p.limit > 0 {
		query.Set("limit", strconv.Itoa(p.limit))
	}
	if p.offset > 0 {
		query.Set("offset", strconv.Itoa(p.offset))
	}
	if p.maxAge > 0 {
		query.Set("maxage", strconv.Itoa(p.maxAge))
	}
	if p.delete {
		query.Set("del", "1")
	}
	u.RawQuery = query.Encode()
	return &u
}

// maxErrorBody is the most of a non-2xx response body that get reads,
// looking for a Newznab error. An <error> document is far smaller.
const maxErrorBody = 64 << 10

// get requests u and decodes the response as a Newznab feed.
func (c *Client) get(ctx context.Context, u *url.URL) (*RSS, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("newznab: %w", c.redactError(err))
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("newznab: %w", c.redactError(err))
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		// Some indexers and proxies send a Newznab error with a 4xx or 5xx
		// status: return it, so callers can test its code. Reading the body
		// also lets the connection be reused.
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		var apiErr *Error
		if _, err := Decode(bytes.NewReader(body)); errors.As(err, &apiErr) {
			return nil, apiErr
		}
		return nil, fmt.Errorf("%w: %s", ErrUnexpectedStatus, resp.Status)
	}
	return Decode(resp.Body)
}

// redactError returns err in a form safe to return to callers. The URL
// quoted by a *url.Error, which holds the API key, is replaced with a
// redacted copy. Any API key or endpoint password in the text of err, or of
// the error a *url.Error wraps, becomes "xxxxx": such text can come from the
// HTTP client, as when a redirect's Location header fails to parse, or from
// a custom transport or CheckRedirect. The result still wraps the original
// errors, so errors.Is(err, context.Canceled) and similar tests keep working.
func (c *Client) redactError(err error) error {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		return c.scrub(err)
	}
	return &url.Error{Op: urlErr.Op, URL: redact(urlErr.URL), Err: c.scrub(urlErr.Err)}
}

// scrub returns err unchanged if its text holds no secret of c, and otherwise
// a wrapper of err whose text has each secret replaced with "xxxxx". Secrets
// are matched as given and in their query- and path-escaped forms, as a URL
// would hold them.
func (c *Client) scrub(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	scrubbed := msg
	for _, secret := range c.secrets() {
		for _, form := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret)} {
			scrubbed = strings.ReplaceAll(scrubbed, form, "xxxxx")
		}
	}
	if scrubbed == msg {
		return err
	}
	return &redactedError{msg: scrubbed, err: err}
}

// secrets returns the values that must not appear in an error message: the
// API key and the endpoint's password, if it has one.
func (c *Client) secrets() []string {
	secrets := []string{c.apiKey}
	if password, ok := c.endpoint.User.Password(); ok && password != "" {
		secrets = append(secrets, password)
	}
	return secrets
}

// redactedError is an error whose text has had secrets removed. It wraps the
// original error for errors.Is and errors.As.
type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }
