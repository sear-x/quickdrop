//go:build !windows

package storage

func configurePicturesFolder(string) error {
	return nil
}
