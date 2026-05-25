package array

func Includes[T comparable](slice []T, value T) bool {
	return IndexOf(slice, value) != -1
}
