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

// Errors returned by the search functions (Search, TVSearch, MovieSearch,
// MusicSearch and BookSearch) and, for ErrUnexpectedStatus, by Caps and Get.
// They are wrapped with details, so test for them with errors.Is.
var (
	// ErrInvalidOption reports a search option with an invalid value, such
	// as a negative limit. It is returned without contacting the indexer.
	ErrInvalidOption = errors.New("newznab: invalid option")

	// ErrUnexpectedStatus reports an HTTP response with a status other than
	// 2xx whose body is not a Newznab error. Newznab reports its own errors
	// as an <error> document (see Error), which is returned as *Error
	// whatever the status, so this usually comes from a proxy or a
	// misconfigured endpoint.
	ErrUnexpectedStatus = errors.New("newznab: unexpected HTTP status")
)

// SearchOption sets a parameter of Client.Search. The options that Search
// shares with other search functions are CommonOption values; WithGroups is
// specific to Search. Options are applied in order. Options that take a
// single value replace the value of an earlier option of the same kind;
// options that take a list add to it.
type SearchOption interface {
	applySearch(*searchParams)
}

// CommonOption sets a parameter shared by several search functions, such as
// the query or the limit. It can be passed to Client.Search as a
// SearchOption, to Client.TVSearch as a TVSearchOption, to
// Client.MovieSearch as a MovieSearchOption, to Client.MusicSearch as a
// MusicSearchOption and to Client.BookSearch as a BookSearchOption.
type CommonOption func(*commonParams)

func (o CommonOption) applySearch(p *searchParams)           { o(&p.commonParams) }
func (o CommonOption) applyTVSearch(p *tvSearchParams)       { o(&p.commonParams) }
func (o CommonOption) applyMovieSearch(p *movieSearchParams) { o(&p.commonParams) }
func (o CommonOption) applyMusicSearch(p *musicSearchParams) { o(&p.commonParams) }
func (o CommonOption) applyBookSearch(p *bookSearchParams)   { o(&p.commonParams) }

// searchOption sets a parameter that only Client.Search accepts.
type searchOption func(*searchParams)

func (o searchOption) applySearch(p *searchParams) { o(p) }

// commonParams holds the parameters shared by the search functions. Zero
// values mean "not sent", leaving the indexer's default in effect.
type commonParams struct {
	query      string
	querySet   bool
	categories []int
	attrs      []string
	extended   bool
	limit      int
	offset     int
	maxAge     int
	delete     bool
}

// searchParams holds the parameters of a t=search request.
type searchParams struct {
	commonParams
	groups []string
}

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

// WithQuery sets the search terms (the q parameter). The indexer matches
// them case-insensitively. q must not be empty or blank: to list everything
// in some categories, leave WithQuery out.
func WithQuery(q string) CommonOption {
	return func(p *commonParams) {
		p.query = q
		p.querySet = true
	}
}

// WithCategories restricts the search to the given category IDs, such as
// 5040 (TV > HD). A release matches if it is in any of them. Category IDs
// must be positive. The indexer skips IDs it does not support.
func WithCategories(ids ...int) CommonOption {
	return func(p *commonParams) {
		p.categories = append(p.categories, ids...)
	}
}

// WithGroups restricts the search to the given Usenet groups, such as
// alt.binaries.teevee. Group names must not be blank or contain commas.
// Only Client.Search accepts it.
func WithGroups(groups ...string) SearchOption {
	return searchOption(func(p *searchParams) {
		p.groups = append(p.groups, groups...)
	})
}

// WithAttrs asks for the given extended attributes on each item, in addition
// to the indexer's default set. Use the Attr* constants, such as AttrGrabs.
// Names must not be blank or contain commas. The indexer ignores WithAttrs
// when WithExtended is given.
func WithAttrs(names ...string) CommonOption {
	return func(p *commonParams) {
		p.attrs = append(p.attrs, names...)
	}
}

// WithExtended asks for every extended attribute the indexer has for each
// item.
func WithExtended() CommonOption {
	return func(p *commonParams) {
		p.extended = true
	}
}

// WithLimit sets the maximum number of items to return. n must not be
// negative; 0 leaves the indexer's default in effect. Indexers cap the limit
// at a maximum of their own. Client.Caps reports both (Limits.Default and
// Limits.Max).
func WithLimit(n int) CommonOption {
	return func(p *commonParams) {
		p.limit = n
	}
}

// WithOffset skips the first n matches, for paging through results with
// WithLimit. n must not be negative. The feed's Channel.Response reports the
// offset and the total number of matches.
func WithOffset(n int) CommonOption {
	return func(p *commonParams) {
		p.offset = n
	}
}

// WithMaxAge restricts the search to releases posted to Usenet in the last
// days days. days must not be negative; 0 means no restriction.
func WithMaxAge(days int) CommonOption {
	return func(p *commonParams) {
		p.maxAge = days
	}
}

// WithDeleteFromCart asks the indexer to remove each item from the user's
// cart when it is downloaded.
func WithDeleteFromCart() CommonOption {
	return func(p *commonParams) {
		p.delete = true
	}
}

// invalidOption returns an error wrapping ErrInvalidOption with a message
// formatted from format and args.
func invalidOption(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidOption, fmt.Sprintf(format, args...))
}

// validate reports the first invalid parameter, wrapped in ErrInvalidOption.
func (p *commonParams) validate() error {
	if p.querySet && strings.TrimSpace(p.query) == "" {
		return invalidOption("query must not be empty or blank")
	}
	for _, id := range p.categories {
		if id <= 0 {
			return invalidOption("category %d is not positive", id)
		}
	}
	if err := validateList("attribute", p.attrs); err != nil {
		return err
	}
	switch {
	case p.limit < 0:
		return invalidOption("limit %d is negative", p.limit)
	case p.offset < 0:
		return invalidOption("offset %d is negative", p.offset)
	case p.maxAge < 0:
		return invalidOption("max age %d is negative", p.maxAge)
	}
	return nil
}

// validate reports the first invalid parameter, wrapped in ErrInvalidOption.
func (p *searchParams) validate() error {
	if err := p.commonParams.validate(); err != nil {
		return err
	}
	return validateList("group", p.groups)
}

// validateList checks names sent as a comma-separated list: each must be
// non-blank and must not contain a comma, which would split it.
func validateList(kind string, names []string) error {
	for _, name := range names {
		if strings.TrimSpace(name) == "" {
			return invalidOption("%s name must not be empty or blank", kind)
		}
		if strings.Contains(name, ",") {
			return invalidOption("%s name %q contains a comma", kind, name)
		}
	}
	return nil
}

// encode sets the query parameters for p in query.
func (p *commonParams) encode(query url.Values) {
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
		opt.applySearch(&p)
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	return c.getFeed(ctx, c.searchURL(&p))
}

// searchURL returns the request URL for a search with parameters p.
func (c *Client) searchURL(p *searchParams) *url.URL {
	query := c.newQuery("search")
	p.commonParams.encode(query)
	if len(p.groups) > 0 {
		query.Set("group", strings.Join(p.groups, ","))
	}
	return c.requestURL(query)
}

// newQuery returns the query parameters of a request for the Newznab
// function named function: the endpoint's own parameters plus t, apikey
// and o.
func (c *Client) newQuery(function string) url.Values {
	query := c.endpoint.Query()
	query.Set("t", function)
	query.Set("apikey", c.apiKey)
	// Decode parses only XML.
	query.Set("o", "xml")
	return query
}

// requestURL returns a copy of the endpoint with query as its query string.
func (c *Client) requestURL(query url.Values) *url.URL {
	u := *c.endpoint
	u.RawQuery = query.Encode()
	return &u
}

// maxErrorBody is the most of a non-2xx response body that send reads,
// looking for a Newznab error. An <error> document is far smaller.
const maxErrorBody = 64 << 10

// getFeed requests u and decodes the response as a Newznab feed.
func (c *Client) getFeed(ctx context.Context, u *url.URL) (*RSS, error) {
	resp, err := c.send(ctx, u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	feed, err := Decode(resp.Body)
	return feed, c.scrubAPIError(err)
}

// send requests u and returns the response if its status is 2xx; the caller
// must close its body. A non-2xx response is read and closed, and returned
// as an *Error if its body is a Newznab error, or as ErrUnexpectedStatus.
// Errors are redacted.
func (c *Client) send(ctx context.Context, u *url.URL) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("newznab: %w", c.redactError(err))
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("newznab: %w", c.redactError(err))
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer resp.Body.Close()
		// Some indexers and proxies send a Newznab error with a 4xx or 5xx
		// status: return it, so callers can test its code. Reading the body
		// also lets the connection be reused.
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		var apiErr *Error
		if _, err := Decode(bytes.NewReader(body)); errors.As(err, &apiErr) {
			return nil, c.scrubAPIError(apiErr)
		}
		return nil, fmt.Errorf("%w: %s", ErrUnexpectedStatus, resp.Status)
	}
	return resp, nil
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
	scrubbed := c.scrubText(msg)
	if scrubbed == msg {
		return err
	}
	return &redactedError{msg: scrubbed, err: err}
}

// scrubText returns s with each secret of c, as given or in its query- or
// path-escaped form, replaced with "xxxxx".
func (c *Client) scrubText(s string) string {
	for _, secret := range c.secrets() {
		for _, form := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret)} {
			s = strings.ReplaceAll(s, form, "xxxxx")
		}
	}
	return s
}

// scrubAPIError removes c's secrets from the description of err if err is
// an *Error, as an indexer may quote the API key it was sent, and returns
// err. The *Error is changed in place, so it must be one just decoded from
// a response; callers can still test it with errors.As.
func (c *Client) scrubAPIError(err error) error {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		apiErr.Description = c.scrubText(apiErr.Description)
	}
	return err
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
