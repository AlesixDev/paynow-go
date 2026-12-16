package transport

import "iter"

// Paginate walks a cursor-paginated endpoint. fetch receives the cursor of the
// last item seen, nil for the first page.
func Paginate[T any](after *string, id func(T) string, fetch func(after *string) ([]T, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		cursor := after

		for {
			items, err := fetch(cursor)

			if err != nil {
				var zero T
				yield(zero, err)
				return
			}

			for _, item := range items {
				if !yield(item, nil) {
					return
				}
			}

			if len(items) == 0 {
				return
			}

			last := id(items[len(items)-1])

			// A cursor that does not advance would loop forever.
			if last == "" || (cursor != nil && *cursor == last) {
				return
			}

			cursor = &last
		}
	}
}
