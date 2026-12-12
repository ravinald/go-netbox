package netbox

import "fmt"

// Identified is a pointer to any model with a NetBox object ID. The generated getters
// have pointer receivers, so the constraint names the pointer type.
type Identified[T any] interface {
	*T
	GetId() int64
}

// PageFetcher fetches one page of objects whose ID is at least start, ordered by ID.
// Implement it by setting Start and Limit on a generated list request and returning
// the page's Results.
type PageFetcher[T any] func(start int64, limit int32) ([]T, error)

// Paginate collects every object a list endpoint returns, a page of limit objects at
// a time, using NetBox's ID cursor (the start parameter, NetBox 4.6 and later).
//
// The cursor is used instead of offset because an offset shifts when rows are created
// or deleted between pages, which skips or repeats objects; an ID cursor does neither.
// NetBox rejects start combined with a custom ordering, so leave Ordering unset.
// A fields= or omit= request must keep id, or the cursor cannot advance.
func Paginate[T any, PT Identified[T]](limit int32, fetch PageFetcher[T]) ([]T, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("paginate: limit must be positive, got %d", limit)
	}

	var all []T
	var start int64
	for {
		page, err := fetch(start, limit)
		if err != nil {
			return all, err
		}
		all = append(all, page...)
		if int32(len(page)) < limit {
			return all, nil
		}

		next := PT(&page[len(page)-1]).GetId() + 1
		if next <= start {
			return all, fmt.Errorf("paginate: cursor did not advance past ID %d; does the request drop the id field?", start)
		}
		start = next
	}
}
