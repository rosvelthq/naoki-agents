package main

import (
	"archive/tar"
	"fmt"
	"os"
)

func (nativeImageMetadata) Special(*os.Root, string, *tar.Header) error {
	return fmt.Errorf("device creation requires Linux")
}
