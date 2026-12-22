<!-- markdownlint-disable -->

<p align="center">
  <img src="assets/crow-logo-gray-bg-round.png" alt="Crow CI logo">
</p>

<p align="center">
  <strong>A slim, self-hostable CI/CD engine that runs every step in a container.</strong>
</p>

<p align="center">
  <a href="https://crowci.com">🐦‍⬛ Website</a>
  |
  <a href="https://docs.crowci.com">📖️ Documentation</a>
  |
  <a href="https://ci.crowci.dev/repos/34">👉️ Live demo</a>
</p>

<p align="center">
  <img src="assets/screenshots/pipeline.png" width="950" alt="A Crow pipeline with its workflows, steps and live log">
</p>

Crow runs your pipelines in containers on servers you control.
It connects to GitHub, GitLab, Forgejo, Gitea and Bitbucket, and one instance can serve several forges at once.
The server needs about 150 MB of memory and runs on SQLite, Postgres or MySQL.

## Features

- Pipelines on Docker, Podman or Kubernetes, and locally on macOS.
- Workflows and steps as a DAG, with a graph view and restarts of single workflows.
- Build caching, artifacts and step outputs passed between steps.
- Integrated secrets, external secret stores, OAuth2, OpenID Connect and LDAP sign-in.
- Global, org and user agents with priorities and labels, and an [autoscaler](https://docs.crowci.com/dev/configuration/autoscaler/) for cloud agents.
- A high-availability server with leader election and a maintenance panel.
- A command palette, themes, a metrics dashboard and email notifications.
- A CLI with an MCP server for coding agents.

<table>
  <tr>
    <td><img src="assets/screenshots/graph.png" alt="Pipeline graph view"></td>
    <td><img src="assets/screenshots/pipelines.png" alt="Pipeline list of a repository"></td>
  </tr>
</table>

## Quickstart

Add a pipeline to your repository as `.crow/build.yaml`:

```yaml
steps:
  - name: test
    image: golang:1.25
    commands:
      - go test ./...
```

Run the server and an agent with the [quickstart guide](https://docs.crowci.com/dev/quickstart/), the [Helm chart](https://docs.crowci.com/dev/installation/helm/) or the [binaries](https://docs.crowci.com/dev/installation/binary/).
Images for the [server](https://codefloe.com/crowci/-/packages/container/crow-server), [agent](https://codefloe.com/crowci/-/packages/container/crow-agent), [CLI](https://codefloe.com/crowci/-/packages/container/crow-cli) and [autoscaler](https://codefloe.com/crowci/-/packages/container/crow-autoscaler) are published on Codefloe.
Woodpecker users can switch with the [migration guide](https://docs.crowci.com/dev/installation/migration/).

## Support

Crow is licensed under Apache 2.0, and is developed and owned by [devXY](https://devxy.io).

<a href="https://liberapay.com/crowci"><img alt="Liberapay receiving" src="https://img.shields.io/liberapay/receives/crowci.svg?logo=liberapay"></a>
<a href="https://liberapay.com/crowci/donate"><img alt="Donate using Liberapay" src="https://img.shields.io/badge/Donate-F6C915?logo=liberapay&logoColor=black"></a>
