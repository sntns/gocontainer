package main

import (
	"github.com/sntns/gocontainer/pkg/container"
	"github.com/spf13/cobra"
)

type CommonOptions struct {
	outdir string
}

func setCommonFlags(command *cobra.Command, opts *CommonOptions) {
	command.Flags().StringVar(&opts.outdir, "outdir", opts.outdir, "The OCI directory for container")
	_ = command.MarkFlagRequired("outdir")
}

var buildCommand = func() *cobra.Command {
	var (
		common      CommonOptions
		binaries    []string
		labels      []string
		copies      []string
		healthcheck string
		from        string
		entrypoint  string
		workdir     string
	)

	command := &cobra.Command{
		Use:   "build",
		Short: "Build new container",
		RunE: func(cmd *cobra.Command, args []string) error {
			cont, err := container.New()
			if err != nil {
				return err
			}

			if from != "" {
				if err = cont.SetBase(from); err != nil {
					return err
				}
			}
			cont.Entrypoint = entrypoint
			cont.WorkingDir = workdir

			err = cont.SetLabels(labels...)
			if err != nil {
				return err
			}

			if healthcheck != "" {
				err = cont.SetHealthcheckFromArg(healthcheck)
				if err != nil {
					return err
				}
			}

			err = cont.Copy(copies...)
			if err != nil {
				return err
			}

			err = cont.AddBinary(binaries)
			if err != nil {
				return err
			}

			err = cont.Save(common.outdir)
			if err != nil {
				return err
			}
			return nil
		},
	}
	setCommonFlags(command, &common)

	command.Flags().StringSliceVar(&binaries, "binary", binaries,
		"Binary to include in container (format: <file>[:<name>]")
	command.Flags().StringSliceVar(&copies, "copy", copies,
		"Copy directory or file to container (format: <file|dir>[:<destination>]")
	command.Flags().StringSliceVar(&labels, "label", labels, "Add LABEL instruction")
	command.Flags().StringVar(&from, "from", from,
		"Base image of the container, from a registry (format: <registry>/<name>[:<tag>|@<digest>]). Its layers go below the "+
			"container's, for each platform of the binaries, and its configuration (environment, user, working directory) is kept")
	command.Flags().StringVar(&entrypoint, "entrypoint", entrypoint,
		"Entrypoint of the container, instead of the first binary (a file of the container)")
	command.Flags().StringVar(&workdir, "workdir", workdir,
		"Working directory of the container (default: /, or the one of the base image with --from). The files the binary reads "+
			"from its working directory, as a configuration file copied to /, are found from /")
	command.Flags().StringVar(&healthcheck, "healthcheck", healthcheck, "Add HEALTHCHECK instruction")

	return command
}()
