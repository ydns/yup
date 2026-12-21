# yup

`yup` updates the IPv4 and IPv6 addresses of your registered [YDNS](https://ydns.io)
hosts. It processes the host list once and exits. For recurring updates, use
a systemd timer or cron.

## Install with Go

With Go installed, run the following command and make sure your Go binary
directory is on your `PATH`.

```sh
go install github.com/ydns/yup/cmd/yup@latest
yup -version
```

To install a specific version, replace `@latest` with a published tag such as
`@v0.1.0`. The binary reports the version without the leading `v`.

## Download and verify

Open **Releases** on the GitHub project page. Download the archive for your
operating system and CPU, plus `SHA256SUMS` from the same release. Choose
`amd64` for Intel or AMD 64-bit systems and `arm64` for Apple Silicon or
64-bit ARM. macOS packages use the name `darwin`. Windows packages are ZIP
files. Linux, macOS and FreeBSD packages use tar.gz.

For example, on Linux with GNU coreutils, run these commands in the download
directory. Replace the example filename with the archive you downloaded.
Check that the output says `OK` for that archive before extracting it.

```sh
sha256sum --check --ignore-missing SHA256SUMS
tar -xzf yup-1.2.3-linux-amd64.tar.gz
```

On macOS, use `shasum -a 256 <archive>`. On Windows, use
`Get-FileHash <archive> -Algorithm SHA256` in PowerShell. Compare the result
with the matching line in `SHA256SUMS` before extracting the archive.

Each archive includes the binary, license, this guide, a sample configuration
and scheduling examples.

## Quick start

1. Register your hosts with YDNS. Under **My Account**, create a standard API
   key for API v2.
2. Save the key on a single line in `yup.key`. On Unix, run `chmod 600 yup.key`.
   On Windows, restrict read access to the account that runs `yup`.
3. Install the binary for your platform as `yup` or `yup.exe` in a directory
   on your `PATH`.

**These commands update live DNS records.** Replace the example hostnames
with your own before running them.

```sh
# Update one A record
yup -host home.ydns.io -key-file ./yup.key

# Update A and AAAA records for two hosts
yup -host home.ydns.io -host vpn.ydns.io -ip both -key-file ./yup.key

# Update only AAAA records using a comma-separated host list
yup -host home.ydns.io,vpn.ydns.io -ip 6 -key-file ./yup.key
```

All hosts in one run share the same API version, credentials and address
families. Use separate configuration files and runs for hosts that belong
to different accounts or require different IP settings.

## Configuration

Use `-config` to load a configuration file. You can copy the
[example configuration](yup.conf.example) or create a file such as
`/etc/yup/yup.conf` with the following settings.

```ini
# The key file resolves to /etc/yup/yup.key
host = home.ydns.io
host = vpn.ydns.io
api = v2
ip = both
key-file = yup.key
log-level = info
# log-file = /var/log/yup/yup.log
```

Run the full configuration or override individual settings on the command line.

```sh
yup -config /etc/yup/yup.conf
# Update only this host over IPv4
yup -config /etc/yup/yup.conf -host home.ydns.io -ip 4
```

### Options

| Command line | Config file | Purpose | Default |
| --- | --- | --- | --- |
| `-host` | `host` | One or more hostnames, repeated or comma-separated | `YDNS_HOST`. At least one host is required. |
| `-api` | `api` | API version, `v2` or `v1` | `v2` |
| `-ip` | `ip` | `4` for A, `6` for AAAA, or `both` | `4` |
| `-username` | `username` | Legacy API username for v1 | `YDNS_USERNAME` |
| `-key-file` | `key-file` | Path to the API key file | Read the key from `YDNS_API_KEY` |
| `-log-file` | `log-file` | Path to the log file | stdout and stderr |
| `-log-level` | `log-level` | `debug`, `info`, `warn` or `error` | `info` |
| `-config` | — | Path to the configuration file | None |
| `-version` | — | Print the version and exit | — |
| `-h` | — | Show help and exit | — |

Command-line options take precedence over the configuration file, followed
by environment variables and built-in defaults. **A single `-host` replaces
the entire host list from the file.** You can also set `YDNS_HOST` to a
comma-separated list. `yup` ignores duplicate names regardless of case and
processes hosts in the order they first appear.

Write one `name = value` pair per line. Leave values unquoted. Blank lines
and lines starting with `#` are ignored. Shell expressions are never expanded.
Only `host` can appear more than once in a file. Unknown options, empty values
and empty list entries cause an error.

Relative key and log file paths in a configuration file resolve against the
directory containing that file. Relative paths on the command line resolve
against the current working directory.

### Credentials and API v1

The key file must contain only the key, without spaces or a prefix. A final
LF or CRLF line ending is optional. Both the command line and the configuration
file accept only a path to the key. If you specify a missing, empty or invalid
key file, `yup` stops even when `YDNS_API_KEY` is set.

For API v1, use your legacy API username and its matching legacy key.
Save these settings in a file such as `legacy.conf`.

```ini
api = v1
username = legacy-user
key-file = legacy.key
host = home.ydns.io, vpn.ydns.io
ip = 4
```

You can also supply the same settings on the command line.

```sh
yup -api v1 -username legacy-user -key-file ./legacy.key -host home.ydns.io,vpn.ydns.io
```

## How updates work

| API | Request to `https://ydns.io` | Authentication |
| --- | --- | --- |
| v2 | `POST /api/v2/update` with a JSON body containing the hostname and `"ip":"auto"` | Bearer token |
| v1 | `GET /api/v1/update/?host=…` | HTTP Basic |

Both APIs receive the User-Agent `yup/<version>; <os>/<arch>`, for example
`yup/0.1.0-dev; linux/amd64`. The OS and architecture identify the platform
the binary was built for.

YDNS uses the source address of the direct HTTPS connection. `yup` ignores
HTTP proxy environment variables and does not follow redirects. With IPv4
behind NAT, YDNS usually sees your router’s public address. With IPv6, the
operating system may select a temporary address. Run `yup` on the device
whose address you want to publish.

For each host, `yup` sends one request per selected address family. With
`both`, it tries IPv4 first, then IPv6. Two hosts with `both` produce four
sequential requests. Each request has a 15-second timeout.

If a request fails, `yup` continues with the remaining updates. Successful
changes stay in effect. YDNS can add a missing A or AAAA record to an
existing host. Updating only one family leaves the other record untouched.

## Logging and exit codes

By default, `yup` writes debug messages, informational messages and warnings
to stdout (`/dev/stdout`) and errors to stderr (`/dev/stderr`). Timestamps
use UTC. This example shows a run in which one of four updates failed.

```text
2026-12-21T16:00:00Z INFO home.ydns.io IPv4: updated 192.0.2.1
2026-12-21T16:00:01Z INFO home.ydns.io IPv6: unchanged 2001:db8::1
2026-12-21T16:00:02Z ERROR vpn.ydns.io IPv4: update failed: HTTP 403 Forbidden
2026-12-21T16:00:03Z INFO vpn.ydns.io IPv6: unchanged 2001:db8::1
2026-12-21T16:00:03Z WARN 1 of 4 updates failed
```

| Minimum level | Messages |
| --- | --- |
| `debug` | All messages, including the host, address family and API at the start of each attempt |
| `info` | Updated and unchanged addresses, warnings and errors |
| `warn` | A summary of partially successful runs and all errors |
| `error` | Errors only |

```sh
yup -config /etc/yup/yup.conf -log-file /var/log/yup/yup.log -log-level debug
```

With `-log-file`, `yup` appends all runtime messages at or above the selected
level, including errors, to one file. The parent directory must exist and be
writable. On Unix, new log files have permissions of 0600 or stricter.
`yup` reopens the file on each run, so you can rotate it with a tool such as
logrotate. Configuration and log file errors go to stderr.

| Exit code | Meaning |
| --- | --- |
| 0 | All updates succeeded, including unchanged addresses, or `yup` displayed help or version information |
| 1 | At least one update failed or `yup` could not write or close the log |
| 2 | Invalid arguments, a configuration error or failure to open the log file |

## Scheduled updates on Linux

The examples use a dedicated `yup` account and store configuration files in
`/etc/yup`. Choose **either systemd or cron** to avoid scheduling duplicate
updates for the same hosts.

### Install the service account and files

These commands assume a fresh Debian installation on amd64. Run them as
root from the directory containing the extracted binary and examples.
Adjust the binary name to match your version and architecture. Have your
local `yup.key` file ready before starting.

```sh
useradd --system --user-group --no-create-home --shell /usr/sbin/nologin yup
install -m 0755 yup-1.2.3-linux-amd64 /usr/local/bin/yup
install -d -o root -g yup -m 0750 /etc/yup
install -d -o yup -g yup -m 0750 /var/log/yup
install -o root -g yup -m 0640 yup.key /etc/yup/yup.key
install -o root -g yup -m 0640 yup.conf.example /etc/yup/yup.conf
editor /etc/yup/yup.conf
```

Replace the example hosts with your own. If you have no IPv6 connectivity,
set `ip = 4`. Before enabling the schedule, run a live update as the service
account to verify file permissions and connectivity.

```sh
runuser -u yup -- /usr/local/bin/yup -config /etc/yup/yup.conf
```

### Option A — systemd

The [service](examples/systemd/yup.service) runs once with restricted write
access. The [timer](examples/systemd/yup.timer) starts the first run one
minute after boot, or immediately if you activate it later. The next run
starts five minutes after the previous run finishes. By default, logs go
to the system journal. For file logging, use a path under `/var/log/yup/`.

```sh
install -m 0644 examples/systemd/yup.service examples/systemd/yup.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now yup.timer
systemctl list-timers yup.timer
journalctl -u yup.service -n 50 --no-pager
```

To trigger an update manually, run `systemctl start yup.service`. An inactive
service after a successful run is normal. The timer stays active. To stop
scheduled updates, run `systemctl disable --now yup.timer`.

### Option B — /etc/cron.d/

The [cron file](examples/cron.d/yup) includes the username required by
system-wide crontabs. It uses `/usr/bin/flock` from util-linux to prevent
overlapping runs. Remove `-log-level error` to use the log level from your
configuration file.

```cron
*/5 * * * * yup /usr/bin/flock -n /var/log/yup/yup.lock /usr/local/bin/yup -config /etc/yup/yup.conf -log-level error
```

Install the supplied file with the following command.

```sh
install -o root -g root -m 0644 examples/cron.d/yup /etc/cron.d/yup
```

Make sure the cron daemon is running. If you use the default output streams,
delivery of error messages depends on your local cron mail settings.

## Troubleshooting

- **HTTP 401 or 403** — Check the key type, expiration date and permissions
  for the affected host. For v1, also verify the legacy username.
- **Only IPv6 fails** — Check IPv6 routing and whether you can reach YDNS
  over IPv6. Use `-ip 4` if you only need to update the A record.
- **Manual updates work but the service fails** — Use `runuser` to check
  file access as the service account. The example service blocks access to
  home directories.
- **The update succeeded but DNS still shows the old address** — YDNS
  publishes changes asynchronously. Resolvers may cache the old address
  until its TTL expires.

## License

[MIT](LICENSE)
