package newznab

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
)

// Errors returned by Get. They are wrapped with details, so test for them
// with errors.Is.
var (
	// ErrMissingID reports an empty or blank release ID. It is returned
	// without contacting the indexer.
	ErrMissingID = errors.New("newznab: missing release ID")

	// ErrUnexpectedResponse reports a 2xx response whose body is neither an
	// NZB nor a Newznab error, such as an HTML login page or a non-XML
	// body. Nothing is written to the destination.
	ErrUnexpectedResponse = errors.New("newznab: unexpected response")
)

// NZBInfo describes an NZB downloaded by Get.
type NZBInfo struct {
	// Filename is the file name the indexer suggests, from the
	// Content-Disposition header, with any directory part removed. It is
	// empty if the indexer suggests none. It comes from the indexer, so
	// check it before using it as a path.
	Filename string

	// ContentType is the Content-Type header, normally "application/x-nzb".
	ContentType string

	// Size is the number of bytes written to the destination.
	Size int64

	// Header holds every response header. Besides Content-Disposition,
	// many indexers send X-DNZB-* headers (such as X-DNZB-Name,
	// X-DNZB-Category and X-DNZB-MoreInfo) that download clients use to
	// name and file the release.
	Header http.Header
}

// Get runs the Newznab get function (t=get), which downloads the NZB of the
// release with the given ID, and writes it to w.
//
// id is the release's GUID, as found in search results. Item.ID extracts it
// from an Item:
//
//	id, ok := item.ID()
//	if !ok {
//		return errors.New("no release ID")
//	}
//	var nzb bytes.Buffer
//	info, err := client.Get(ctx, id, &nzb)
//
// Get sends the request to the client's endpoint with the client's API key.
// It does not use the item's Link or Enclosure URL, which hold the
// indexer's copy of the key and might name another host.
//
// The NZB is copied to w as the indexer sends it; Get checks only that its
// root element is <nzb>. Nothing is written to w unless the response is an
// NZB. If the download fails partway, w may hold part of it.
//
// An empty or blank id is reported as ErrMissingID before any request is
// made. Leading and trailing white space is removed from id before it is
// sent. If the indexer answers with a Newznab error, such as
// ErrCodeNoSuchItem or ErrCodeDownloadLimit, Get returns an *Error, even
// when the error comes with a non-2xx HTTP status. Any other non-2xx
// response is reported as ErrUnexpectedStatus, and a 2xx response that is
// neither an NZB nor an error as ErrUnexpectedResponse. Error messages
// never include the API key or the endpoint's password.
func (c *Client) Get(ctx context.Context, id string, w io.Writer) (*NZBInfo, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrMissingID
	}
	resp, err := c.send(ctx, c.getURL(id))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// Newznab reports errors with a 2xx status too, so look at the root
	// element before writing anything to w. The prolog of an NZB (XML
	// declaration and DOCTYPE) is far shorter than maxErrorBody.
	br := bufio.NewReaderSize(resp.Body, maxErrorBody)
	head, err := br.Peek(maxErrorBody)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("newznab: reading NZB: %w", c.redactError(err))
	}
	contentType := resp.Header.Get("Content-Type")
	switch root, ok := rootElement(head); {
	case ok && root == "nzb":
	case ok && root == "error":
		// Decode returns the *Error, or why it could not be decoded.
		_, err := Decode(br)
		return nil, c.scrubAPIError(err)
	default:
		what := "body is not XML"
		if ok {
			what = fmt.Sprintf("root element %q", root)
		}
		if contentType != "" {
			what += fmt.Sprintf(", Content-Type %q", contentType)
		}
		return nil, fmt.Errorf("%w: %s", ErrUnexpectedResponse, what)
	}

	n, err := io.Copy(w, br)
	if err != nil {
		return nil, fmt.Errorf("newznab: copying NZB: %w", c.redactError(err))
	}
	return &NZBInfo{
		Filename:    dispositionFilename(resp.Header.Get("Content-Disposition")),
		ContentType: contentType,
		Size:        n,
		Header:      resp.Header,
	}, nil
}

// getURL returns the request URL for getting the NZB of release id.
func (c *Client) getURL(id string) *url.URL {
	query := c.newQuery("get")
	query.Set("id", id)
	return c.requestURL(query)
}

// rootElement returns the local name of the root element of the XML
// document that starts with head, and false if head does not start with
// XML or holds no start element.
//
// Only the root element's name is needed, and element names in an NZB or a
// Newznab error are ASCII, so the declared encoding is not decoded: any
// ASCII-compatible encoding is read as is, including ones that Decode does
// not support.
func rootElement(head []byte) (string, bool) {
	d := xml.NewDecoder(bytes.NewReader(head))
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	for {
		tok, err := d.Token()
		if err != nil {
			return "", false
		}
		if start, ok := tok.(xml.StartElement); ok {
			return start.Name.Local, true
		}
	}
}

// dispositionFilename returns the file name in a Content-Disposition header
// value (filename or filename*), with any directory part removed, or "" if
// there is none.
func dispositionFilename(header string) string {
	if header == "" {
		return ""
	}
	_, params, err := mime.ParseMediaType(header)
	if err != nil {
		return ""
	}
	name := params["filename"]
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSpace(name)
	if name == "." || name == ".." {
		return ""
	}
	return name
}
