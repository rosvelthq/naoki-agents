package notion

import "context"

// Paginate collects all pages of results from a cursor-based paginated API call.
func Paginate[T any](ctx context.Context, fn func(ctx context.Context, cursor *string) ([]T, bool, *string, error)) ([]T, error) {
	var all []T
	var cursor *string

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		results, hasMore, nextCursor, err := fn(ctx, cursor)
		if err != nil {
			return nil, err
		}

		all = append(all, results...)

		if !hasMore || nextCursor == nil {
			break
		}
		cursor = nextCursor
	}

	return all, nil
}
