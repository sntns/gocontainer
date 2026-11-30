package container

import (
	"os"

	digest "github.com/opencontainers/go-digest"
	ocischema "github.com/opencontainers/image-spec/specs-go"
	ocischemav1 "github.com/opencontainers/image-spec/specs-go/v1"
)

type Container struct {
	Blobs         []Blob
	Shared        []ocischemav1.Descriptor
	SharedDiffIDs []digest.Digest
	Layout        ocischemav1.ImageLayout
	Index         ocischemav1.Index
	Labels        map[string]string
	Healthcheck   *HealthcheckConfig
	// Entrypoint replaces the binary as the entrypoint of the container, when it is not empty.
	Entrypoint string
	// WorkingDir is the working directory of the container, when it is not empty: "/" by default, and, on a base image,
	// the one of the base image.
	WorkingDir string

	// base is the image the layers are added to: without it, the container holds only what is added.
	base *base
}

type Layer struct {
}

func New() (*Container, error) {
	cont := &Container{
		Index: ocischemav1.Index{
			MediaType: ocischemav1.MediaTypeImageIndex,
			Versioned: ocischema.Versioned{
				SchemaVersion: 2,
			},
			Manifests: []ocischemav1.Descriptor{},
		},
		Layout: ocischemav1.ImageLayout{
			Version: ocischemav1.ImageLayoutVersion,
		},
		Labels: map[string]string{},
	}
	return cont, nil
}

func (c *Container) Save(dirname string) error {
	_, err := os.Stat(dirname)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
	} else {
		err := os.RemoveAll(dirname)
		if err != nil {
			return err
		}
	}
	err = os.MkdirAll(dirname, 0755)
	if err != nil {
		return err
	}

	if err := c.WriteIndex(dirname); err != nil {
		return err
	}

	if err := c.WriteLayout(dirname); err != nil {
		return err
	}

	if err := c.WriteBlobs(dirname); err != nil {
		return err
	}

	return nil
}
