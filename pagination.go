package meadow

import (
	"context"
	"fmt"
	"iter"
	"strconv"
)

// Page is one page of a list. Data holds its items. When HasMore is true,
// NextCursor is set and [Page.NextPage] fetches the page after it.
//
// To read every item, from this page on, range over [Page.All]:
//
//	page, err := client.Sandboxes.List(ctx, nil)
//	for sandbox, err := range page.All(ctx) { ... }
type Page[T any] struct {
	// Data holds the items on this page, newest first.
	Data []T `json:"data"`
	// HasMore is true when another page follows.
	HasMore bool `json:"has_more"`
	// NextCursor is the cursor of the next page, nil on the last page.
	NextCursor *string `json:"next_cursor"`

	fetch func(ctx context.Context, cursor string) (*Page[T], error)
}

// Format prints the page: each item through its own Format, HasMore and
// NextCursor. It never prints the client the page fetches with.
func (p Page[T]) Format(f fmt.State, _ rune) {
	cursor := "nil"
	if p.NextCursor != nil {
		cursor = strconv.Quote(*p.NextCursor)
	}
	_, _ = fmt.Fprintf(f, "meadow.Page{Data: %v, HasMore: %t, NextCursor: %s}", p.Data, p.HasMore, cursor)
}

// NextPage fetches the page after this one. It returns nil and no error on
// the last page.
func (p *Page[T]) NextPage(ctx context.Context) (*Page[T], error) {
	if !p.HasMore || p.NextCursor == nil || *p.NextCursor == "" || p.fetch == nil {
		return nil, nil
	}
	return p.fetch(ctx, *p.NextCursor)
}

// All yields every item on this page and on the pages after it, fetching each
// next page when the one before is used up. It stops at the first error,
// which it yields with the zero T.
func (p *Page[T]) All(ctx context.Context) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for page := p; page != nil; {
			for _, item := range page.Data {
				if !yield(item, nil) {
					return
				}
			}
			next, err := page.NextPage(ctx)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			page = next
		}
	}
}

type listEnvelope[T any] struct {
	Data []T `json:"data"`
}
