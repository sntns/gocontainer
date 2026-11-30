package container_test

import (
	"archive/tar"
	"bytes"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/stretchr/testify/require"

	"github.com/sntns/gocontainer/pkg/container"
)

// baseImage pushes a base image of a layer, with the configuration of an image to be run by a user.
func baseImage(t *testing.T, host string) string {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	body := []byte("from the base")
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "etc/base", Mode: 0o644, Size: int64(len(body))}))
	_, err := tw.Write(body)
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(buf.Bytes())), nil })
	require.NoError(t, err)

	image, err := mutate.Append(empty.Image, mutate.Addendum{Layer: layer, History: v1.History{CreatedBy: "base layer"}})
	require.NoError(t, err)
	image, err = mutate.Config(image, v1.Config{
		Env:          []string{"PATH=/usr/bin", "FROM_BASE=yes"},
		User:         "472",
		WorkingDir:   "/usr/share/base",
		Entrypoint:   []string{"/run.sh"},
		Cmd:          []string{"--base-argument"},
		ExposedPorts: map[string]struct{}{"3000/tcp": {}},
		Labels:       map[string]string{"from": "base", "kept": "yes"},
	})
	require.NoError(t, err)
	// empty.Image has no platform: the image is a linux/amd64 one.
	file, err := image.ConfigFile()
	require.NoError(t, err)
	file.OS, file.Architecture = "linux", "amd64"
	image, err = mutate.ConfigFile(image, file)
	require.NoError(t, err)
	reference := host + "/base:1"
	ref, err := name.ParseReference(reference)
	require.NoError(t, err)
	require.NoError(t, remote.Write(ref, image))
	return reference
}

func buildBinary(t *testing.T, dir string) string {
	t.Helper()
	source := filepath.Join(dir, "main.go")
	require.NoError(t, os.WriteFile(source, []byte("package main\n\nfunc main() {}\n"), 0o644))
	out := filepath.Join(dir, "app")
	cmd := exec.Command("go", "build", "-o", out, source)
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
	return out
}

func readLayerFile(t *testing.T, layer v1.Layer, file string) (string, bool) {
	t.Helper()
	r, err := layer.Uncompressed()
	require.NoError(t, err)
	defer r.Close()
	tr := tar.NewReader(r)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return "", false
		}
		require.NoError(t, err)
		if strings.TrimPrefix(header.Name, "/") == strings.TrimPrefix(file, "/") {
			content, err := io.ReadAll(tr)
			require.NoError(t, err)
			return string(content), true
		}
	}
}

// image reads the image of the platform of a saved container, as a registry would be given it.
func savedImage(t *testing.T, dir string) v1.Image {
	t.Helper()
	index, err := layout.ImageIndexFromPath(dir)
	require.NoError(t, err)
	manifest, err := index.IndexManifest()
	require.NoError(t, err)
	require.Len(t, manifest.Manifests, 1)
	platforms, err := index.ImageIndex(manifest.Manifests[0].Digest)
	require.NoError(t, err)
	platformManifest, err := platforms.IndexManifest()
	require.NoError(t, err)
	require.Len(t, platformManifest.Manifests, 1)
	image, err := platforms.Image(platformManifest.Manifests[0].Digest)
	require.NoError(t, err)
	return image
}

func TestBuildOnABaseImage(t *testing.T) {
	server := httptest.NewServer(registry.New())
	defer server.Close()
	base := baseImage(t, strings.TrimPrefix(server.URL, "http://"))
	app := buildBinary(t, t.TempDir())
	config := filepath.Join(t.TempDir(), "settings")
	require.NoError(t, os.WriteFile(config, []byte("setting"), 0o644))

	c, err := container.New()
	require.NoError(t, err)
	require.NoError(t, c.SetBase(base))
	c.Entrypoint = "/entrypoint.sh"
	require.NoError(t, c.SetLabels("own=label"))
	require.NoError(t, c.Copy(config+":/etc/app/settings"))
	require.NoError(t, c.AddBinary([]string{app + ":/usr/local/bin/app"}))
	out := filepath.Join(t.TempDir(), "container")
	require.NoError(t, c.Save(out))

	image := savedImage(t, out)
	layers, err := image.Layers()
	require.NoError(t, err)
	// The layer of the base, the files copied, the binary.
	require.Len(t, layers, 3)

	content, found := readLayerFile(t, layers[0], "etc/base")
	require.True(t, found)
	require.Equal(t, "from the base", content)
	content, found = readLayerFile(t, layers[1], "/etc/app/settings")
	require.True(t, found)
	require.Equal(t, "setting", content)
	_, found = readLayerFile(t, layers[2], "/usr/local/bin/app")
	require.True(t, found)

	file, err := image.ConfigFile()
	require.NoError(t, err)
	require.Equal(t, "linux", file.OS)
	require.Equal(t, "amd64", file.Architecture)
	require.Len(t, file.RootFS.DiffIDs, 3)
	require.Equal(t, []string{"PATH=/usr/bin", "FROM_BASE=yes"}, file.Config.Env, "the environment of the base")
	require.Equal(t, "472", file.Config.User, "the user of the base")
	require.Equal(t, "/usr/share/base", file.Config.WorkingDir)
	require.Equal(t, []string{"/entrypoint.sh"}, file.Config.Entrypoint)
	require.Empty(t, file.Config.Cmd, "the command of the base is not the argument of the new entrypoint")
	require.Contains(t, file.Config.ExposedPorts, "3000/tcp")
	require.Equal(t, map[string]string{"from": "base", "kept": "yes", "own": "label"}, file.Config.Labels)
	// One history entry for the layer of the base, one for each layer added.
	require.Len(t, file.History, 3)
	require.Equal(t, "base layer", file.History[0].CreatedBy)
}

func TestEntrypointDefaultsToTheBinary(t *testing.T) {
	server := httptest.NewServer(registry.New())
	defer server.Close()
	base := baseImage(t, strings.TrimPrefix(server.URL, "http://"))
	c, err := container.New()
	require.NoError(t, err)
	require.NoError(t, c.SetBase(base))
	require.NoError(t, c.AddBinary([]string{buildBinary(t, t.TempDir()) + ":/app"}))
	out := filepath.Join(t.TempDir(), "container")
	require.NoError(t, c.Save(out))
	file, err := savedImage(t, out).ConfigFile()
	require.NoError(t, err)
	require.Equal(t, []string{"/app"}, file.Config.Entrypoint)
}

func TestBaseImageOfAnotherPlatformIsRefused(t *testing.T) {
	server := httptest.NewServer(registry.New())
	defer server.Close()
	base := baseImage(t, strings.TrimPrefix(server.URL, "http://"))
	source := filepath.Join(t.TempDir(), "main.go")
	require.NoError(t, os.WriteFile(source, []byte("package main\n\nfunc main() {}\n"), 0o644))
	out := filepath.Join(filepath.Dir(source), "app")
	cmd := exec.Command("go", "build", "-o", out, source)
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0")
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))

	c, err := container.New()
	require.NoError(t, err)
	require.NoError(t, c.SetBase(base))
	require.Error(t, c.AddBinary([]string{out}), "the base is linux/amd64")
}

func TestUnknownBaseImage(t *testing.T) {
	server := httptest.NewServer(registry.New())
	defer server.Close()
	c, err := container.New()
	require.NoError(t, err)
	require.NoError(t, c.SetBase(strings.TrimPrefix(server.URL, "http://")+"/absent:1"))
	require.Error(t, c.AddBinary([]string{buildBinary(t, t.TempDir())}))
}

func TestBuildOnABaseImageIsReproducible(t *testing.T) {
	server := httptest.NewServer(registry.New())
	defer server.Close()
	base := baseImage(t, strings.TrimPrefix(server.URL, "http://"))
	app := buildBinary(t, t.TempDir())
	digests := []string{}
	for i := 0; i < 2; i++ {
		c, err := container.New()
		require.NoError(t, err)
		require.NoError(t, c.SetBase(base))
		require.NoError(t, c.AddBinary([]string{app + ":/app"}))
		out := filepath.Join(t.TempDir(), "container")
		require.NoError(t, c.Save(out))
		digest, err := savedImage(t, out).Digest()
		require.NoError(t, err)
		digests = append(digests, digest.String())
	}
	require.Equal(t, digests[0], digests[1], "the same inputs give the same image")
}

func TestWorkingDirectoryOfTheContainer(t *testing.T) {
	server := httptest.NewServer(registry.New())
	defer server.Close()
	base := baseImage(t, strings.TrimPrefix(server.URL, "http://"))
	app := buildBinary(t, t.TempDir())

	build := func(workdir string, withBase bool) string {
		c, err := container.New()
		require.NoError(t, err)
		if withBase {
			require.NoError(t, c.SetBase(base))
		}
		c.WorkingDir = workdir
		require.NoError(t, c.AddBinary([]string{app + ":/app"}))
		out := filepath.Join(t.TempDir(), "container")
		require.NoError(t, c.Save(out))
		file, err := savedImage(t, out).ConfigFile()
		require.NoError(t, err)
		return file.Config.WorkingDir
	}
	require.Equal(t, "/", build("", false), "/ by default")
	require.Equal(t, "/usr/share/base", build("", true), "the one of the base image on a base")
	require.Equal(t, "/", build("/", true), "set, it replaces the one of the base image")
	require.Equal(t, "/srv", build("/srv", false))
}
