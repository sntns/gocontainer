package container

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"

	digest "github.com/opencontainers/go-digest"
)

type Blob struct {
	Sha256 digest.Digest
	Data   []byte
	// Open gives the content of a blob too large to hold in memory, as the layers of a base image: it is
	// streamed to the layout when the container is saved. Data is not used then.
	Open func() (io.ReadCloser, error)
}

func (c *Container) addBlob(data []byte) (digest.Digest, int64, error) {
	h := sha256.Sum256(data)
	dig := digest.NewDigestFromBytes(digest.SHA256, h[:])

	c.Blobs = append(c.Blobs, Blob{
		Sha256: dig,
		Data:   data,
	})

	return dig, int64(len(data)), nil
}

func (c *Container) WriteBlobs(dirname string) error {
	dir := filepath.Join(dirname, "blobs", "sha256")
	err := os.MkdirAll(dir, 0755)
	if err != nil {
		return err
	}

	for _, blob := range c.Blobs {
		name := filepath.Join(dir, blob.Sha256.Encoded())
		if blob.Open == nil {
			if err := os.WriteFile(name, blob.Data, 0644); err != nil {
				return err
			}
			continue
		}
		if err := writeStreamed(name, blob); err != nil {
			return err
		}
	}
	return nil
}

// writeStreamed writes a blob from its source, once: the layers shared by several platforms are the same file.
func writeStreamed(name string, blob Blob) error {
	if _, err := os.Stat(name); err == nil {
		return nil
	}
	source, err := blob.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	// Written aside, then renamed: a layer that fails half way leaves no partial blob in the layout.
	file, err := os.CreateTemp(filepath.Dir(name), ".blob-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(file, hash), source); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if got := digest.NewDigestFromBytes(digest.SHA256, hash.Sum(nil)); got != blob.Sha256 {
		return fmt.Errorf("blob %s: content is %s", blob.Sha256, got)
	}
	if err := os.Chmod(file.Name(), 0644); err != nil {
		return err
	}
	return os.Rename(file.Name(), name)
}
