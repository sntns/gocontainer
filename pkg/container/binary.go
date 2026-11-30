package container

import (
	"encoding/json"
	"slices"
	"strings"

	digest "github.com/opencontainers/go-digest"
	ocischema "github.com/opencontainers/image-spec/specs-go"
	ocischemav1 "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/sntns/gocontainer/pkg/binary"
)

type Binary struct {
	Platform ocischemav1.Platform
	File     string
}

func (c *Container) createImageFromBinary(
	target string, path string, pf binary.Platform,
) (digest.Digest, int64, error) {
	rootfs, diffid, err := c.createLayerFrom(target, path)
	if err != nil {
		return digest.Digest(""), 0, err
	}

	// What is below the layers of the container: the layers of its base image, for this platform.
	var below *baseLayers
	if c.base != nil {
		if below, err = c.addBaseLayers(pf); err != nil {
			return digest.Digest(""), 0, err
		}
	}
	var belowLayers []ocischemav1.Descriptor
	var belowDiffIDs []digest.Digest
	if below != nil {
		belowLayers, belowDiffIDs = below.layers, below.diffIDs
	}

	config, err := c.createConfig(
		target,
		slices.Concat(belowDiffIDs, c.SharedDiffIDs, []digest.Digest{diffid}),
		pf,
		below,
	)
	if err != nil {
		return digest.Digest(""), 0, err
	}

	m := ocischemav1.Manifest{
		MediaType: ocischemav1.MediaTypeImageManifest,
		Versioned: ocischema.Versioned{
			SchemaVersion: 2,
		},
		Config: config,
		Layers: slices.Concat(belowLayers, c.Shared, []ocischemav1.Descriptor{rootfs}),
	}

	b, err := json.MarshalIndent(m, "", "    ")
	if err != nil {
		return digest.Digest(""), 0, err
	}

	return c.addBlob(b)
}

func (c *Container) addBinary(fnamepair string) (ocischemav1.Descriptor, error) {
	file, fname, found := strings.Cut(fnamepair, ":")
	if !found {
		fname = file
	}

	pf, err := binary.GetInfo(file)
	if err != nil {
		return ocischemav1.Descriptor{}, err
	}

	dig, size, err := c.createImageFromBinary(fname, file, pf)
	if err != nil {
		return ocischemav1.Descriptor{}, err
	}

	return ocischemav1.Descriptor{
		MediaType: ocischemav1.MediaTypeImageManifest,
		Digest:    dig,
		Size:      size,
		Platform: &ocischemav1.Platform{
			Architecture: string(pf.Architecture),
			OS:           string(pf.OS),
		},
	}, nil
}

func (c *Container) AddBinary(fnames []string) error {
	index := ocischemav1.Index{
		MediaType: ocischemav1.MediaTypeImageIndex,
		Versioned: ocischema.Versioned{
			SchemaVersion: 2,
		},
		Manifests: []ocischemav1.Descriptor{},
	}

	for _, fname := range fnames {
		desc, err := c.addBinary(fname)
		if err != nil {
			return err
		}
		index.Manifests = append(index.Manifests, desc)
	}

	slices.SortStableFunc(index.Manifests, func(a, b ocischemav1.Descriptor) int {
		return strings.Compare(a.Platform.OS+"/"+a.Platform.Architecture, b.Platform.OS+"/"+b.Platform.Architecture)
	})

	b, err := json.MarshalIndent(index, "", "    ")
	if err != nil {
		return err
	}

	dig, size, err := c.addBlob(b)
	if err != nil {
		return err
	}
	c.Index.Manifests = append(c.Index.Manifests, ocischemav1.Descriptor{
		MediaType: ocischemav1.MediaTypeImageIndex,
		Digest:    dig,
		Size:      size,
	})
	return nil
}
