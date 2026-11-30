package meadow

import (
	"context"
	"fmt"
	"iter"
	"net/http"
	"strconv"
)

// Page is one page of a list. Data holds its items. When HasMore is true,
// NextCursor is set and [Page.NextPage] fetches the page after it.
//
// To read every item, from this page on, range over [Page.All]; to read
// page by page, range over [Page.Pages] or loop on [Page.HasNextPage]:
//
//	page, err := client.Sandboxes.List(ctx, nil)
//	for sandbox, err := range page.All(ctx) { ... }
type Page[T any] struct {
	// Data holds the items on this page, in the order the API sent them.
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

// HasNextPage reports whether a page follows this one, so that
// [Page.NextPage] fetches it. It is has_next_page in the Python SDK and
// hasNextPage in the Node SDK.
func (p *Page[T]) HasNextPage() bool {
	return p.HasMore && p.NextCursor != nil && *p.NextCursor != "" && p.fetch != nil
}

// NextPage fetches the page after this one. It returns nil and no error on
// the last page.
func (p *Page[T]) NextPage(ctx context.Context) (*Page[T], error) {
	if !p.HasNextPage() {
		return nil, nil
	}
	return p.fetch(ctx, *p.NextCursor)
}

// Pages yields this page and each page after it, fetching the next one when
// the loop asks for it, as iter_pages does in the Python SDK. It stops at the
// first error, which it yields with a nil page.
//
//	for page, err := range first.Pages(ctx) {
//		if err != nil {
//			return err
//		}
//		fmt.Println(len(page.Data))
//	}
func (p *Page[T]) Pages(ctx context.Context) iter.Seq2[*Page[T], error] {
	return func(yield func(*Page[T], error) bool) {
		for page := p; page != nil; {
			if !yield(page, nil) {
				return
			}
			next, err := page.NextPage(ctx)
			if err != nil {
				yield(nil, err)
				return
			}
			page = next
		}
	}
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

// listEnvelope is the answer of a list that has no pages.
type listEnvelope[T any] struct {
	Data []T `json:"data"`
}

// getPage fetches one page of a cursor list. build is the generated request
// builder of the list, and setCursor sets the Cursor field of its params.
// The page's NextPage fetches the next one with the same params and opts.
func getPage[T, P any](ctx context.Context, c *Client, params *P, opts []RequestOption,
	build func(server string, params *P) (*http.Request, error), setCursor func(*P, *string),
) (*Page[T], error) {
	var p P
	if params != nil {
		p = *params
	}
	page := &Page[T]{}
	err := c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return build(server, &p)
	}}, page)
	if err != nil {
		return nil, err
	}
	page.fetch = func(ctx context.Context, cursor string) (*Page[T], error) {
		next := p
		setCursor(&next, &cursor)
		return getPage[T](ctx, c, &next, opts, build, setCursor)
	}
	return page, nil
}
