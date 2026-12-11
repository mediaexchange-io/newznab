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
