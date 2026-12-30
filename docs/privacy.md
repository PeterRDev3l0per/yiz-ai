# Privacy

yiz-ai sends no telemetry. It collects no usage data and contacts no analytics server.

## Updates and downloads

Gentle AI contacts GitHub to check for new versions of the external tools. If it finds a GitHub token in `GITHUB_TOKEN`, `GH_TOKEN`, or the `gh` CLI, it sends that token to the GitHub API to authenticate version checks.

Installing or updating components downloads them from their publishers, such as GitHub, the npm registry, and the Go module proxy. Those services receive your IP address, as with any web request, and apply their own privacy policies.

## Tools you connect

Gentle AI configures AI agents and optional components that you choose. Once configured, they connect to their own services: your agent sends prompts and code to its model provider, and Context7 receives documentation queries. Their privacy policies apply. [Engram](https://github.com/Gentleman-Programming/engram) stores memories locally by default.
