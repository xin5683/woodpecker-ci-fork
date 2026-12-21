// Copyright 2026 Crow Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package artifact holds the commands managing the artifacts of a repository.
package artifact

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"text/template"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/common"
	"codefloe.com/crowci/crow/v7/cli/internal"
	"codefloe.com/crowci/crow/v7/cli/output"
	crow "codefloe.com/crowci/crow/v7/crow-go/crow"
	shared_utils "codefloe.com/crowci/crow/v7/shared/utils"
)

// perPage is the most artifacts the server returns in one page.
const perPage = 50

// Command exports the artifact command set.
var Command = &cli.Command{
	Name:  "artifact",
	Usage: "manage artifacts",
	Commands: []*cli.Command{
		{
			Name:      "ls",
			Usage:     "list artifacts",
			ArgsUsage: "[repo-id|repo-full-name]",
			Action:    list,
			Flags: append(common.OutputFlags("table"), &cli.Int64Flag{
				Name:  "pipeline-id",
				Usage: "only list the artifacts of this pipeline (its id, not its number)",
			}),
		},
		{
			Name:      "download",
			Usage:     "download an artifact archive",
			ArgsUsage: "<repo-id|repo-full-name> <artifact-id>",
			Action:    download,
			Flags: []cli.Flag{&cli.StringFlag{
				Name:    "output",
				Aliases: []string{"o"},
				Usage:   "file to write to, - for stdout",
				Value:   "artifact.tar.zst",
			}},
		},
		{
			Name:      "rm",
			Usage:     "remove an artifact",
			ArgsUsage: "<repo-id|repo-full-name> <artifact-id>",
			Action:    remove,
		},
		{
			Name:      "purge",
			Usage:     "remove all artifacts of a repository",
			ArgsUsage: "<repo-id|repo-full-name>",
			Action:    purge,
		},
	},
}

func list(ctx context.Context, c *cli.Command) error {
	client, err := internal.NewClient(ctx, c)
	if err != nil {
		return err
	}
	return listWithClient(c, client, os.Stdout, os.Stderr)
}

// listAll requests the artifacts page by page until a page comes back short.
func listAll(client crow.Client, repoID, pipelineID int64) (*crow.RepoArtifacts, error) {
	all := &crow.RepoArtifacts{Entries: []*crow.Artifact{}}
	for page := 1; page <= shared_utils.MaxPages; page++ {
		result, err := client.RepoArtifactList(repoID, pipelineID, crow.ListOptions{Page: page, PerPage: perPage})
		if err != nil {
			return nil, err
		}
		all.Enabled = result.Enabled
		all.Entries = append(all.Entries, result.Entries...)
		if len(result.Entries) < perPage {
			return all, nil
		}
	}
	return nil, fmt.Errorf("artifact listing did not end after %d pages", shared_utils.MaxPages)
}

func listWithClient(c *cli.Command, client crow.Client, out, errOut io.Writer) error {
	repoID, err := internal.ParseRepo(client, c.Args().First())
	if err != nil {
		return err
	}
	artifacts, err := listAll(client, repoID, c.Int64("pipeline-id"))
	if err != nil {
		return err
	}
	if !artifacts.Enabled {
		_, _ = fmt.Fprintln(errOut, "Note: artifacts are disabled on the server")
	}

	outFmt, outOpt := output.ParseOutputOptions(c.String("output"))
	switch outFmt {
	case "json":
		return output.WriteJSON(out, artifacts)
	case "yaml":
		return output.WriteYAML(out, artifacts)
	case "go-template":
		if len(outOpt) < 1 {
			return fmt.Errorf("%w: missing template", output.ErrOutputOptionRequired)
		}
		tmpl, err := template.New("_").Parse(outOpt[0] + "\n")
		if err != nil {
			return err
		}
		return tmpl.Execute(out, artifacts)
	default:
		table := output.NewTable(out)
		field := func(name string, fn func(*crow.Artifact) string) {
			table.AddFieldFn(name, func(obj any) string {
				entry, ok := obj.(*crow.Artifact)
				if !ok {
					return ""
				}
				return fn(entry)
			})
		}
		field("ID", func(entry *crow.Artifact) string { return strconv.FormatInt(entry.ID, 10) })
		field("Name", func(entry *crow.Artifact) string { return entry.Name })
		field("PipelineID", func(entry *crow.Artifact) string { return strconv.FormatInt(entry.PipelineID, 10) })
		field("Size", func(entry *crow.Artifact) string { return humanize.IBytes(uint64(max(entry.Size, 0))) })
		field("Expires", func(entry *crow.Artifact) string { return humanize.Time(time.Unix(entry.Expires, 0)) })
		field("SHA256", func(entry *crow.Artifact) string { return entry.SHA256 })

		cols := []string{"ID", "Name", "Pipeline_ID", "Size", "Expires"}
		if len(outOpt) > 0 {
			cols = outOpt
		}
		if !c.Bool("output-no-headers") {
			table.WriteHeader(cols)
		}
		for _, entry := range artifacts.Entries {
			if err := table.Write(cols, entry); err != nil {
				return err
			}
		}
		return table.Flush()
	}
}

// parseArgs resolves the repo and artifact ID of a command.
func parseArgs(c *cli.Command, client crow.Client) (repoID, artifactID int64, err error) {
	if c.Args().Len() != 2 { //nolint:mnd
		return 0, 0, fmt.Errorf("expected arguments <repo-id|repo-full-name> <artifact-id>")
	}
	artifactID, err = strconv.ParseInt(c.Args().Get(1), 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid artifact id '%s': %w", c.Args().Get(1), err)
	}
	repoID, err = internal.ParseRepo(client, c.Args().Get(0))
	return repoID, artifactID, err
}

func download(ctx context.Context, c *cli.Command) error {
	client, err := internal.NewClient(ctx, c)
	if err != nil {
		return err
	}
	return downloadWithClient(c, client)
}

func downloadWithClient(c *cli.Command, client crow.Client) error {
	repoID, artifactID, err := parseArgs(c, client)
	if err != nil {
		return err
	}
	body, err := client.RepoArtifactDownload(repoID, artifactID)
	if err != nil {
		return err
	}
	defer body.Close()

	if c.String("output") == "-" {
		_, err = io.Copy(c.Root().Writer, body)
		return err
	}
	file, err := os.Create(c.String("output"))
	if err != nil {
		return err
	}
	written, err := io.Copy(file, body)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.Root().Writer, "Wrote %s to %s\n", humanize.IBytes(uint64(written)), c.String("output"))
	return nil
}

func remove(ctx context.Context, c *cli.Command) error {
	client, err := internal.NewClient(ctx, c)
	if err != nil {
		return err
	}
	return removeWithClient(c, client)
}

func removeWithClient(c *cli.Command, client crow.Client) error {
	repoID, artifactID, err := parseArgs(c, client)
	if err != nil {
		return err
	}
	if err := client.RepoArtifactDelete(repoID, artifactID); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.Root().Writer, "Successfully removed artifact %d from repository %s\n", artifactID, c.Args().Get(0))
	return nil
}

func purge(ctx context.Context, c *cli.Command) error {
	client, err := internal.NewClient(ctx, c)
	if err != nil {
		return err
	}
	return purgeWithClient(c, client)
}

func purgeWithClient(c *cli.Command, client crow.Client) error {
	if c.Args().Len() != 1 {
		return fmt.Errorf("expected argument <repo-id|repo-full-name>")
	}
	repoID, err := internal.ParseRepo(client, c.Args().First())
	if err != nil {
		return err
	}
	result, err := client.RepoArtifactPurge(repoID)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.Root().Writer, "Removed %d artifacts (%s) of repository %s\n",
		result.ArtifactsRemoved, humanize.IBytes(uint64(max(result.ArtifactsFreed, 0))), c.Args().First())
	return nil
}
