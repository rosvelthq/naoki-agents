package array

func Map[T, R any](slice []T, f func(T, int) R) []R {
	result := make([]R, len(slice))
	for i, v := range slice {
		result[i] = f(v, i)
	}
	return result
}
