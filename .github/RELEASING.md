# Publishing yup on GitHub

Use the contents of the standalone yup directory as the repository root.
The root must contain `go.mod`, `build.sh`, `cmd/`, `examples/`, and
`.github/workflows/release.yml`. Include the hidden `.github` directory and
`.gitignore`. Exclude local credentials, build outputs and the parent
project's GitLab configuration. The GitLab jobs use a separate tag namespace.

Enable GitHub Actions and allow the official checkout, setup-go,
upload-artifact and download-artifact actions. The publish job uses the
built-in `GITHUB_TOKEN` with `contents: write`. No personal token or YDNS
credentials are needed. Restrict creation, modification and deletion of
`v*` tags to maintainers using a repository ruleset.

Pull requests and pushes to `main` run tests, vet and a full packaging check.
Only a pushed SemVer tag starting with `v` publishes a release. Tag the
reviewed commit after its checks pass. For a first trial, use a prerelease.

```sh
git tag -a v0.1.0-rc.1 -m "yup 0.1.0-rc.1"
git push origin v0.1.0-rc.1
```

Check the Actions run, download an archive, verify its checksum and run
the binary with `-version`. To publish a stable release, tag the desired
commit with a stable version such as `v0.1.0` and push that tag separately.
GitHub generates the release notes. The workflow never overwrites an
existing release.

For a local packaging check on Linux or macOS, run
`bash .github/package.sh v0.1.0-rc.1` from a clean checkout with Go, Bash,
tar, zip, unzip and sha256sum available. The script creates `release/`
and refuses to reuse an existing release directory.

## Dependency updates

Enable the Renovate GitHub App for `ydns/yup` or include this repository in
your self-hosted Renovate instance. Keep `renovate.json` on the default branch.
Renovate opens pull requests for Go modules, the Go directive and GitHub
Actions. It pins action references to commit digests. Review Go upgrades
carefully because the directive sets both the minimum Go version for users
and the version used by CI. Updates require review and are not auto-merged.
