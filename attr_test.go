package newznab

import (
	"testing"
	"time"

	"github.com/aegisdesign-io/assert"
)

func item(attrs ...string) Item {
	var it Item
	for i := 0; i+1 < len(attrs); i += 2 {
		it.Attrs = append(it.Attrs, Attr{Name: attrs[i], Value: attrs[i+1]})
	}
	return it
}

func TestAttrAndAttrValues(t *testing.T) {
	Assert := assert.With(t)

	it := item("category", "5000", "size", "10", "category", "5030")

	v, ok := it.Attr("category")
	Assert.That(ok).IsTrue()
	Assert.That(v).IsEqualTo("5000") // the first value

	v, ok = it.Attr("missing")
	Assert.That(ok).IsFalse()
	Assert.That(v).IsEmpty()

	Assert.That(it.AttrValues("category")).IsEqualTo([]string{"5000", "5030"})
	Assert.That(it.AttrValues("missing")).IsNil()
}

func TestSize(t *testing.T) {
	tests := []struct {
		name   string
		it     Item
		want   int64
		wantOK bool
	}{
		{"attr", item("size", "144967295"), 144967295, true},
		{"large attr", item("size", "53687091200"), 53687091200, true},
		{"attr wins over enclosure", Item{Attrs: []Attr{{"size", "5"}}, Enclosure: Enclosure{Length: 9}}, 5, true},
		{"enclosure fallback", Item{Enclosure: Enclosure{Length: 9}}, 9, true},
		{"neither", Item{}, 0, false},
		{"unparseable attr", item("size", "big"), 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			Assert := assert.With(t)
			got, ok := tt.it.Size()
			Assert.That(ok).IsEqualTo(tt.wantOK)
			Assert.That(got).IsEqualTo(tt.want)
		})
	}
}

func TestCategoryIDs(t *testing.T) {
	Assert := assert.With(t)

	it := item("category", "5000", "category", " 5030 ", "category", "TV", "size", "1")
	Assert.That(it.CategoryIDs()).IsEqualTo([]int{5000, 5030})
	Assert.That(Item{}.CategoryIDs()).IsNil()
}

func TestIntAccessors(t *testing.T) {
	it := item("grabs", "12", "files", "34", "comments", "2")
	bad := item("grabs", "many", "files", "", "comments", "1.5")

	accessors := map[string]struct {
		fn   func(Item) (int, bool)
		want int
	}{
		"Grabs":        {Item.Grabs, 12},
		"Files":        {Item.Files, 34},
		"CommentCount": {Item.CommentCount, 2},
	}
	for name, a := range accessors {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)
			got, ok := a.fn(it)
			Assert.That(ok).IsTrue()
			Assert.That(got).IsEqualTo(a.want)

			_, ok = a.fn(bad)
			Assert.That(ok).IsFalse()

			got, ok = a.fn(Item{})
			Assert.That(ok).IsFalse()
			Assert.That(got).IsEqualTo(0)
		})
	}
}

func TestPassword(t *testing.T) {
	tests := []struct {
		name   string
		it     Item
		want   Password
		wantOK bool
	}{
		{"none", item("password", "0"), PasswordNone, true},
		{"rar", item("password", "1"), PasswordRar, true},
		{"inner", item("password", "2"), PasswordInner, true},
		{"unparseable", item("password", "yes"), PasswordNone, false},
		{"missing", Item{}, PasswordNone, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			Assert := assert.With(t)
			got, ok := tt.it.Password()
			Assert.That(ok).IsEqualTo(tt.wantOK)
			Assert.That(got).IsEqualTo(tt.want)
		})
	}
}

func TestUsenetDate(t *testing.T) {
	Assert := assert.With(t)

	got, ok := item("usenetdate", "Sun, 06 Jun 2010 16:59:02 +0000").UsenetDate()
	Assert.That(ok).IsTrue()
	Assert.That(got).IsEqualTo(time.Date(2010, 6, 6, 16, 59, 2, 0, time.UTC))

	got, ok = item("usenetdate", "last week").UsenetDate()
	Assert.That(ok).IsFalse()
	Assert.That(got).IsEqualTo(time.Time{})

	got, ok = Item{}.UsenetDate()
	Assert.That(ok).IsFalse()
	Assert.That(got).IsEqualTo(time.Time{})
}

func TestID(t *testing.T) {
	const id = "6e26d2a6f7174dfe8e40d8726c161fec"
	getLink := "https://api.example.com/api?t=get&id=" + id + "&apikey=key"
	tests := map[string]struct {
		item Item
		want string
	}{
		"guid attr": {
			item: item(AttrGUID, " "+id+" "),
			want: id,
		},
		"guid attr first": {
			item: Item{
				Attrs:     []Attr{{Name: AttrGUID, Value: id}},
				Link:      "https://api.example.com/api?t=get&id=other",
				GUID:      GUID{Value: "another"},
				Enclosure: Enclosure{URL: "https://api.example.com/api?t=get&id=other"},
			},
			want: id,
		},
		"blank guid attr": {
			item: Item{Attrs: []Attr{{Name: AttrGUID, Value: " "}}, Link: getLink},
			want: id,
		},
		"enclosure": {
			item: Item{Enclosure: Enclosure{URL: getLink}},
			want: id,
		},
		"enclosure before link": {
			item: Item{
				Enclosure: Enclosure{URL: getLink},
				Link:      "https://api.example.com/api?t=get&id=other",
			},
			want: id,
		},
		"link": {
			item: Item{Link: getLink},
			want: id,
		},
		"link not get": {
			item: Item{Link: "https://api.example.com/api?t=details&id=other", GUID: GUID{Value: id}},
			want: id,
		},
		"bare guid": {
			item: Item{GUID: GUID{Value: " " + id + " "}},
			want: id,
		},
		"permalink guid query": {
			item: Item{GUID: GUID{Value: "https://example.com/search?guid=" + id, IsPermaLink: true}},
			want: id,
		},
		"permalink id query": {
			item: Item{GUID: GUID{Value: "https://example.com/details?id=" + id, IsPermaLink: true}},
			want: id,
		},
		"permalink path": {
			item: Item{GUID: GUID{Value: "http://servername.com/rss/viewnzb/" + id, IsPermaLink: true}},
			want: id,
		},
		"permalink path trailing slash": {
			item: Item{GUID: GUID{Value: "https://indexer.example/details/" + id + "/", IsPermaLink: true}},
			want: id,
		},
		"permalink escaped slash": {
			item: Item{GUID: GUID{Value: "https://indexer.example/details/a%2Fb", IsPermaLink: true}},
			want: "a/b",
		},
		"permalink escaped characters": {
			item: Item{GUID: GUID{Value: "https://indexer.example/details/a%20b", IsPermaLink: true}},
			want: "a b",
		},
		"permalink nzb file": {
			item: Item{GUID: GUID{Value: "https://indexer.example/getnzb/" + id + ".nzb", IsPermaLink: true}},
			want: id,
		},
		"permalink nzb file upper case": {
			item: Item{GUID: GUID{Value: "https://indexer.example/getnzb/" + id + ".NZB"}},
			want: id,
		},
		"relative permalink": {
			item: Item{GUID: GUID{Value: "/details/" + id, IsPermaLink: true}},
			want: id,
		},
		"relative permalink query": {
			item: Item{GUID: GUID{Value: "/details?id=" + id, IsPermaLink: true}},
			want: id,
		},
		"bare guid permalink": {
			item: Item{GUID: GUID{Value: id, IsPermaLink: true}},
			want: id,
		},
		"slash guid not permalink": {
			item: Item{GUID: GUID{Value: "ab/cd"}},
			want: "ab/cd",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			got, ok := tc.item.ID()
			Assert.That(ok).IsTrue()
			Assert.That(got).IsEqualTo(tc.want)
		})
	}
}

func TestIDNone(t *testing.T) {
	tests := map[string]Item{
		"empty":               {},
		"blank":               {GUID: GUID{Value: " "}, Attrs: []Attr{{Name: AttrGUID, Value: ""}}},
		"link not get":        {Link: "https://api.example.com/api?t=details&id=x"},
		"get link without id": {Link: "https://api.example.com/api?t=get"},
		"unparsable link":     {Link: "http://[::1/api?t=get&id=x"},
		"permalink empty id":  {GUID: GUID{Value: "https://example.com/search?guid="}},
		"permalink no path":   {GUID: GUID{Value: "https://example.com"}},
		"permalink root":      {GUID: GUID{Value: "https://example.com/"}},
		"permalink dot":       {GUID: GUID{Value: "https://example.com/."}},
		"relative root":       {GUID: GUID{Value: "/", IsPermaLink: true}},
	}
	for name, it := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			got, ok := it.ID()
			Assert.That(ok).IsFalse()
			Assert.That(got).IsEmpty()
		})
	}
}

// TestIDSearchFeed checks that every item of a real feed yields its guid
// attribute, and that the link and the guid element agree with it.
func TestIDSearchFeed(t *testing.T) {
	Assert := assert.With(t)

	feed, err := decodeFile(t, "search.xml")
	Assert.That(err).IsOk()
	stopOnFailure(t)
	Assert.That(len(feed.Channel.Items) > 0).IsTrue()

	for _, it := range feed.Channel.Items {
		want, ok := it.Attr(AttrGUID)
		Assert.That(ok).IsTrue()

		got, ok := it.ID()
		Assert.That(ok).IsTrue()
		Assert.That(got).IsEqualTo(want)

		Assert.That(getLinkID(it.Link)).IsEqualTo(want)
		Assert.That(guidID(it.GUID)).IsEqualTo(want)
	}
}
