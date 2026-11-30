# GoContainer

[![Go Version](https://img.shields.io/github/go-mod/go-version/sntns/gocontainer)](https://golang.org/)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Report Card](https://goreportcard.com/badge/github.com/sntns/gocontainer)](https://goreportcard.com/report/github.com/sntns/gocontainer)

A tool to generate Docker/OCI containers for Go applications without requiring Docker or complex build setups.

## Features

- 🚀 Generate OCI-compliant containers directly from Go binaries
- 🔧 Cross-platform support (Linux, macOS, Windows)
- 📦 Minimal container images with only necessary files
- 🏥 Health check support
- 🏷️ Custom labels and metadata
- 📁 File and directory copying capabilities
- 🧱 Build on a base image of a registry (`--from`), as the FROM of a Dockerfile
- 🎯 No Docker daemon required

## Installation

### From Source

```bash
go install github.com/sntns/gocontainer/cmd/gocontainer@latest
```

### From Releases

Download the latest binary from the [releases page](https://github.com/sntns/gocontainer/releases).

## Quick Start

1. Build your Go application:
   ```bash
   go build -o myapp main.go
   ```

2. Generate an OCI container:
   ```bash
   gocontainer build --binary myapp --outdir ./container-output
   ```

3. The generated container can be used with any OCI-compatible runtime (Docker, Podman, etc.):
   ```bash
   # Import into Docker
   docker import ./container-output myapp:latest
   
   # Or use with Podman
   podman import ./container-output myapp:latest
   ```

### Try the Demo

If you have the repository cloned, you can quickly try GoContainer with our examples:

```bash
# Clone and run demo
git clone https://github.com/sntns/gocontainer.git
cd gocontainer
make demo

# The demo creates a container from the webserver example
# Check the output in examples/webserver/container-output/
```

## Usage

### Basic Container Creation

Create a container with a single binary:

```bash
gocontainer build \
  --binary ./myapp \
  --outdir ./output
```

### Advanced Usage

Create a container with multiple binaries, files, labels, and health checks:

```bash
gocontainer build \
  --binary ./myapp:/usr/local/bin/myapp \
  --binary ./helper:/usr/local/bin/helper \
  --copy ./config:/etc/myapp \
  --copy ./static:/var/www \
  --label "version=1.0.0" \
  --label "maintainer=me@example.com" \
  --healthcheck "--interval=30s --timeout=3s --retries=3 CMD [\"myapp\", \"health\"]" \
  --outdir ./container-output
```

### Command Options

- `--binary <file>[:<name>]`: Binary to include in container (can be used multiple times)
- `--copy <source>[:<destination>]`: Copy files or directories to container (can be used multiple times)  
- `--label <key=value>`: Add metadata labels (can be used multiple times)
- `--from <image>`: Base image of the container, from a registry (`<registry>/<name>[:<tag>|@<digest>]`)
- `--entrypoint <file>`: Entrypoint of the container, instead of the first binary
- `--workdir <directory>`: Working directory of the container (default `/`, or the one of the base image with `--from`)
- `--healthcheck <config>`: Add health check instruction
- `--outdir <directory>`: Output directory for the OCI container (required)

### On a base image

By default the container holds only what you add. With `--from`, its layers go on the ones of an image of a
registry, as the `FROM` of a Dockerfile:

```bash
gocontainer build \
  --from ghcr.io/grafana/grafana:13.2.5 \
  --binary ./sync:/usr/local/bin/sync \
  --copy ./entrypoint.sh:/entrypoint.sh \
  --entrypoint /entrypoint.sh \
  --outdir ./output
```

- The base image is read for the platform of each binary (`linux/amd64`, `linux/arm64`), and its layers are written in
  the output with the container's. A binary whose platform the base image does not have is refused.
- Its configuration is kept: environment, user, working directory, exposed ports, volumes, labels, history and health
  check. The container sets its labels, its health check and its entrypoint.
- The entrypoint is the first binary, or `--entrypoint` (a file of the container, such as a script). The command of the
  base image is dropped: it would be the arguments of the new entrypoint.
- The working directory is the one of the base image, as its other settings: `--workdir /` puts it back where the
  container's own files are (a binary reading `./config.yaml` from a configuration file copied to `/`).
- The registry credentials are those of the Docker configuration (`docker login`, credential helpers).

### Health Check Format

The health check flag accepts Docker-style health check syntax:

```bash
--healthcheck "--interval=30s --timeout=3s --retries=3 CMD [\"myapp\", \"health\"]"
```

## Examples

See the [examples](examples/) directory for complete usage examples:

- [Simple web server](examples/webserver/)
- [Multi-binary application](examples/multi-binary/)
- [Application with configuration files](examples/with-config/)

## Library Usage

GoContainer can also be used as a library in your Go applications:

```go
package main

import (
    "github.com/sntns/gocontainer/pkg/container"
)

func main() {
    // Create a new container
    cont, err := container.New()
    if err != nil {
        panic(err)
    }

    // Add binaries
    err = cont.AddBinary([]string{"./myapp"})
    if err != nil {
        panic(err)
    }

    // Set labels
    err = cont.SetLabels("version=1.0.0", "app=myapp")
    if err != nil {
        panic(err)
    }

    // Save the container
    err = cont.Save("./output")
    if err != nil {
        panic(err)
    }
}
```

## How It Works

GoContainer generates OCI-compliant container images by:

1. **Binary Analysis**: Detecting the target platform (OS/architecture) of Go binaries
2. **Layer Creation**: Building filesystem layers with your binaries and files
3. **Metadata Generation**: Creating proper OCI image configuration with labels, health checks, and entry points
4. **OCI Layout**: Outputting a complete OCI image layout that can be imported into any container runtime

The generated containers are minimal and contain only the files you specify, resulting in smaller image sizes and improved security.

## Requirements

- Go 1.19 or later
- Target binaries must be statically linked (default for Go)

## Contributing

We welcome contributions! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for details on how to contribute to this project.

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## Related Projects

- [OCI Image Specification](https://github.com/opencontainers/image-spec)
- [Go Containers](https://github.com/google/go-containerregistry)
- [BuildKit](https://github.com/moby/buildkit)