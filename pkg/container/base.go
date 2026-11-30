package container

import (
	"fmt"
	"io"
	"time"

	digest "github.com/opencontainers/go-digest"
	ocischemav1 "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/sntns/gocontainer/pkg/binary"
)

// base is the image the container is built on: its layers go below the ones of the container, and its
// configuration (environment, user, working directory, ports, volumes, labels, history) is kept.
type base struct {
	reference name.Reference
	options   []remote.Option
}

// SetBase builds the container on an image of a registry, as the FROM of a Dockerfile: the layers of the image,
// for each platform of the binaries, then the ones of the container. The registry credentials are those of the
// Docker configuration (docker login, credential helpers).
func (c *Container) SetBase(reference string, options ...remote.Option) error {
	parsed, err := name.ParseReference(reference)
	if err != nil {
		return fmt.Errorf("base image %q: %w", reference, err)
	}
	options = append([]remote.Option{remote.WithAuthFromKeychain(authn.DefaultKeychain)}, options...)
	c.base = &base{reference: parsed, options: options}
	return nil
}

// baseLayers is what the base image holds for a platform.
type baseLayers struct {
	layers   []ocischemav1.Descriptor
	diffIDs  []digest.Digest
	config   *v1.ConfigFile
	platform binary.Platform
}

func (c *Container) addBaseLayers(pf binary.Platform) (*baseLayers, error) {
	options := append(append([]remote.Option{}, c.base.options...), remote.WithPlatform(v1.Platform{
		OS:           string(pf.OS),
		Architecture: string(pf.Architecture),
	}))
	image, err := remote.Image(c.base.reference, options...)
	if err != nil {
		return nil, fmt.Errorf("base image %s for %s: %w", c.base.reference, pf, err)
	}
	config, err := image.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("base image %s for %s: %w", c.base.reference, pf, err)
	}
	if config.OS != "" && config.OS != string(pf.OS) || config.Architecture != "" && config.Architecture != string(pf.Architecture) {
		return nil, fmt.Errorf("base image %s is %s/%s, the binary is %s", c.base.reference, config.OS, config.Architecture, pf)
	}
	layers, err := image.Layers()
	if err != nil {
		return nil, fmt.Errorf("base image %s for %s: %w", c.base.reference, pf, err)
	}
	below := &baseLayers{config: config, platform: pf}
	for _, layer := range layers {
		dig, err := layer.Digest()
		if err != nil {
			return nil, err
		}
		size, err := layer.Size()
		if err != nil {
			return nil, err
		}
		diffID, err := layer.DiffID()
		if err != nil {
			return nil, err
		}
		mediaType, err := layer.MediaType()
		if err != nil {
			return nil, err
		}
		open := layer.Compressed
		c.addBlobFrom(digest.Digest(dig.String()), open)
		below.layers = append(below.layers, ocischemav1.Descriptor{
			MediaType: layerMediaType(string(mediaType)),
			Digest:    digest.Digest(dig.String()),
			Size:      size,
		})
		below.diffIDs = append(below.diffIDs, digest.Digest(diffID.String()))
	}
	return below, nil
}

// layerMediaType gives the OCI type of a layer of a Docker image: the content is the same.
func layerMediaType(mediaType string) string {
	switch mediaType {
	case "application/vnd.docker.image.rootfs.diff.tar.gzip", "application/vnd.docker.image.rootfs.foreign.diff.tar.gzip":
		return ocischemav1.MediaTypeImageLayerGzip
	default:
		return mediaType
	}
}

func (c *Container) addBlobFrom(dig digest.Digest, open func() (io.ReadCloser, error)) {
	for _, blob := range c.Blobs {
		if blob.Sha256 == dig {
			return
		}
	}
	c.Blobs = append(c.Blobs, Blob{Sha256: dig, Open: open})
}

// applyTo gives the configuration of the container what the base image configures: the container only sets its
// entrypoint, its labels and its health check. added is the number of layers the container adds to the base.
func (b *baseLayers) applyTo(config *Image, c *Container, added int) {
	from := b.config.Config
	to := &config.Config
	config.Author = b.config.Author
	to.Env = from.Env
	to.User = from.User
	if from.WorkingDir != "" {
		to.WorkingDir = from.WorkingDir
	}
	// The command of the base would be given to the new entrypoint as its arguments.
	to.Cmd = nil
	to.Volumes = from.Volumes
	to.ExposedPorts = from.ExposedPorts
	labels := map[string]string{}
	for key, value := range from.Labels {
		labels[key] = value
	}
	for key, value := range c.Labels {
		labels[key] = value
	}
	if len(labels) > 0 {
		to.Labels = labels
	}
	if to.Healthcheck == nil && from.Healthcheck != nil {
		to.Healthcheck = &HealthcheckConfig{
			Test:        from.Healthcheck.Test,
			Interval:    durationOf(from.Healthcheck.Interval),
			Timeout:     durationOf(from.Healthcheck.Timeout),
			StartPeriod: durationOf(from.Healthcheck.StartPeriod),
			Retries:     from.Healthcheck.Retries,
		}
	}
	// The history of the base image, then one entry for each layer added: the entries of the layers it holds
	// must stay as many as its layers.
	history := append([]ocischemav1.History{}, toOCIHistory(b.config.History)...)
	now := Epoch()
	for i := 0; i < added; i++ {
		history = append(history, ocischemav1.History{Created: &now, CreatedBy: "gocontainer"})
	}
	config.History = history
}

func durationOf(d time.Duration) *time.Duration {
	if d == 0 {
		return nil
	}
	return &d
}

func toOCIHistory(history []v1.History) []ocischemav1.History {
	result := make([]ocischemav1.History, 0, len(history))
	for _, entry := range history {
		item := ocischemav1.History{
			CreatedBy:  entry.CreatedBy,
			Author:     entry.Author,
			Comment:    entry.Comment,
			EmptyLayer: entry.EmptyLayer,
		}
		if !entry.Created.IsZero() {
			created := entry.Created.Time
			item.Created = &created
		}
		result = append(result, item)
	}
	return result
}
