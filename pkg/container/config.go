package container

import (
	"encoding/json"
	"os"
	"strconv"
	"time"

	digest "github.com/opencontainers/go-digest"
	ocischemav1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/sntns/gocontainer/pkg/binary"
)

// Epoch is the time stamped in the image: SOURCE_DATE_EPOCH, or the Unix epoch, for reproducible images.
func Epoch() time.Time {
	if seconds, err := strconv.ParseInt(os.Getenv("SOURCE_DATE_EPOCH"), 10, 64); err == nil {
		return time.Unix(seconds, 0).UTC()
	}
	return time.Unix(0, 0).UTC()
}

type (
	// Image is copied from ocischemav1 (except the Config)
	Image struct {
		Created      *time.Time            `json:"created,omitempty"`
		Author       string                `json:"author,omitempty"`
		Architecture string                `json:"architecture"`
		OS           string                `json:"os"`
		Config       ImageConfig           `json:"config,omitempty"`
		RootFS       ocischemav1.RootFS    `json:"rootfs"`
		History      []ocischemav1.History `json:"history,omitempty"`
	}

	// ImageConfig is copied from ocischemav1.ImageConfig, only selecting
	// used item and adding:
	//   - healthcheck
	ImageConfig struct {
		// ImageConfig defines the execution parameters which should be used as a base
		// when running a container using an image.
		Entrypoint []string `json:"Entrypoint,omitempty"`
		Cmd        []string `json:"Cmd,omitempty"`
		WorkingDir string   `json:"WorkingDir,omitempty"`
		User       string   `json:"User,omitempty"`
		Env        []string `json:"Env,omitempty"`

		Healthcheck  *HealthcheckConfig  `json:"Healthcheck,omitempty"`
		Volumes      map[string]struct{} `json:"Volumes,omitempty"`
		ExposedPorts map[string]struct{} `json:"ExposedPorts,omitempty"`
		Labels       map[string]string   `json:"Labels,omitempty"`
	}
)

func (c *Container) createConfig(
	entrypoint string, diffIDs []digest.Digest, pf binary.Platform, below *baseLayers,
) (ocischemav1.Descriptor, error) {
	if c.Entrypoint != "" {
		entrypoint = c.Entrypoint
	}
	created := Epoch()
	config := Image{
		Architecture: string(pf.Architecture),
		OS:           string(pf.OS),
		Created:      &created,
		Config: ImageConfig{
			Entrypoint: []string{
				entrypoint,
			},
			Healthcheck: c.Healthcheck,
			WorkingDir:  "/",
			Labels:      c.Labels,
		},
		RootFS: ocischemav1.RootFS{
			Type:    "layers",
			DiffIDs: diffIDs,
		},
	}

	if below != nil {
		below.applyTo(&config, c, len(diffIDs)-len(below.diffIDs))
	}
	if c.WorkingDir != "" {
		config.Config.WorkingDir = c.WorkingDir
	}

	b, err := json.MarshalIndent(config, "", "    ")
	if err != nil {
		return ocischemav1.Descriptor{}, err
	}

	dig, size, err := c.addBlob(b)
	if err != nil {
		return ocischemav1.Descriptor{}, err
	}

	return ocischemav1.Descriptor{
		MediaType: ocischemav1.MediaTypeImageConfig,
		Digest:    dig,
		Size:      size,
	}, nil
}
