# Security model

## Administrative boundary

`soju-tui` is a local frontend for `sojuctl`. Authorization comes from the
current Unix account's write access to Soju's `unix+admin://` socket; no Soju
administrator username is hard-coded or stored.

The admin socket grants powerful control over all Soju users. Limit access to
trusted local administrators. The setup wizard applies a per-user ACL and never
makes the socket world-writable.

The setup wizard installs a root-owned mode-`0755` copy in
`/usr/local/bin/soju-tui`; it does not create a link into a user-writable Git
checkout. It rejects symbolic links and install directories that are not
root-owned or that are writable by a group or other users, including every
ancestor directory. Custom installation paths beneath home directories or
world-writable temporary directories are therefore not accepted. Dot components
and repeated separators are rejected before filesystem operations. A multiple-link file
is never trusted as current. Updates use a temporary file in the destination
directory followed by an atomic rename, and replacing an existing file requires
confirmation.

Production setup rejects development, dirty, and unknown builds. The normal
installation downloads the architecture-matched release and its
`SHA256SUMS` manifest over HTTPS, verifies the downloaded binary before use,
and compares the installed copy by SHA-256 after atomic replacement. Checksum
validation precedes the candidate version probe, which runs as the selected
unprivileged administrator; a rejected checksum never executes the candidate. An
explicit `--binary` installation can be verified with `--checksums`, including
the manifest generated in `dist/`. Checksums detect corruption; release
authenticity also depends on trusted GitHub transport, branch protection,
workflow integrity, and release access controls. The manually dispatched
release workflow receives repository contents write permission only in its
publishing job and uses the short-lived GitHub Actions token. It does not
require a stored token or private GPG key. Local release builds continue to
require a signed tag.

CI exercises the release installer on Linux with a real unprivileged account.
Downloaded public release artifacts use a root-owned, traversable temporary
directory so the selected administrator can execute the candidate for version
verification. A single cleanup handler removes release and atomic-install
temporary files on success, failure, or interruption. Setup always creates its
release workspace under `/tmp` rather than trusting an inherited `TMPDIR`.

Debian packages install a root-owned executable at `/usr/bin/soju-tui`. They
contain no `preinst`, `postinst`, `prerm`, or `postrm` scripts and no systemd
unit, so package installation, upgrade, and removal cannot modify Soju or grant
administrative access. Package contents include the guided
`/usr/sbin/soju-tui-setup` helper, but it runs only when an administrator
explicitly invokes it. The helper configures socket access without downloading,
validating, or replacing a TUI binary, preserving `dpkg` ownership of
`/usr/bin/soju-tui`.

Release CI compares each packaged executable byte-for-byte with its verified
raw architecture artifact, checks package paths and modes, rejects maintainer
scripts and bundled systemd units, verifies release checksums, and exercises
install, upgrade, and removal in clean Debian and Ubuntu containers. The ARM64
package receives the same metadata and content validation when lifecycle
containers execute on the AMD64 GitHub host. Dependency license notices are
generated from the module metadata embedded in both binaries, and generation
fails if their dependency versions differ or a module lacks a license file.
The package documents its intentional static-Go Lintian exception; weekly
vulnerability scans and release gates require rebuilding when the Go standard
library or a linked module needs a security update.

## Command execution

Every operation uses an argument vector with `exec.CommandContext`. User input
is not interpolated into shell syntax, and the program never invokes `sh -c`.
Inputs containing NUL, carriage return, or newline are rejected.

Combined `sojuctl` output is limited to 4 MiB per invocation. Exceeding that
limit cancels the command and discards the partial response so discovery cannot
mistake truncated output for a complete result. Pipe draining is limited to one
second after process exit or cancellation, including when a descendant keeps a
pipe open. Cancellation does not roll back an already applied Soju operation;
check its state before retrying a mutation.

Optional Linux runtime-age enrichment invokes resolved `systemctl` and
`journalctl` executables directly with argument vectors; it never invokes
`sudo` or a shell. The service unit is restricted to systemd unit-name
characters. User and network names are quoted as literal journal-search values,
the journal query returns at most one record, command output is bounded, and
all probes have a deadline. Each probe accepts at most 64 KiB of stdout and
discards the response on overflow or command failure. Pipe draining is limited
to one second after process exit or cancellation, including when a descendant
keeps stdout open. The journal search starts at the current service
process timestamp so records from a previous process are rejected. Missing or
ambiguous evidence produces no timing claim.

Built-in Soju-TUI help is compiled static text. Documentation URLs are shown
for copying only; the help action does not launch a browser, make a network
request, invoke `sojuctl`, or execute a shell.

Vim and WASD letter aliases are translated only after form and confirmation
input has been handled. Those letters therefore remain literal in usernames,
passwords, commands, notices, and exact confirmation phrases.

Read-only actions execute directly. Every mutation has a review screen;
destructive and high-risk changes require an exact typed phrase. Exiting also
requires confirmation, including while an operation is running.

Changing a network from SASL EXTERNAL/CertFP to SASL PLAIN requires the exact
phrase `SET SASL PLAIN`. Resetting and erasing all saved SASL credentials uses
the separate `RESET SASL` phrase.

Soju account password replacement is authorized by administrative-socket
access; `sojuctl` does not request or verify the old password. The dedicated
change workflow therefore makes the operator confirm the selected account and
enter the new password twice. Administrator reset additionally requires the
exact phrase `RESET USER PASSWORD USERNAME` and uses destructive coloring.

Privilege grants, server TLS pin changes, connect commands, client-device trust,
server-wide notices, limit overrides, and explicit clears also use typed
phrases. Lower-risk creates and edits still require a `y` confirmation after
the redacted argument preview.

Confirmation color communicates the operation's effect, not whether approval
can be skipped: green adds an object or credential, blue changes state, and red
deletes, clears, resets, or replaces existing state. Every color still requires
explicit approval, and high-risk additions such as administrator or client
certificate registration retain their exact typed phrase.

## Web Push cleanup

The [Web Push workflow](usage.md#web-push-subscriptions) uses the existing
admin socket. The compatible fork returns opaque references and timestamps
without sending subscription endpoints or push keys to the TUI. References
can appear in process arguments and command previews. They grant no access
without administrator privileges.

The TUI requires the exact phrase `REMOVE WEB PUSH`. The fork checks each
reference against the selected user and network or account-wide scope and
removes the selection in one transaction. A changed or missing record
invalidates the batch. Age alone cannot establish that a subscription is
unused. Removing an active record can interrupt notifications.

## Secrets

The saved profile contains only config and executable paths and is created with
mode `0600`. Passwords are held only for the operation that needs them, must be
entered twice for account replacement, and are redacted from previews and
captured output.

Network connect commands and raw network commands are redacted in their
entirety because operators commonly use them for NickServ credentials. They
remain single argument-vector values and require high-risk confirmation before
execution.

`sojuctl` accepts some secrets as command arguments. They can therefore be
briefly visible to same-host process inspection while the process runs. Protect
the host, admin socket, and administrator account accordingly.

The host certificate viewer reads only an absolute public-certificate path. It
reports the configured private-key path for clarity but never opens that file.

Upstream CertFP generation is a separate per-user, per-network operation. The
TUI performs a read-only fingerprint preflight first. Existing fingerprints are
shown before replacement. The state is checked again after typed confirmation;
a concurrent change or any unexpected preflight error blocks generation instead
of guessing that no certificate exists.

## Scope

The TUI does not edit Soju's config, database, listeners, or service definition.
The explicit system setup wizard is the only component that requests elevated
access; normal TUI operation and `soju-tui -setup` never invoke `sudo`. Package
maintainer scripts never invoke the wizard.

Runtime-age inspection does not modify the Soju unit or journal permissions.
Do not grant broad journal access solely for this cosmetic feature without
reviewing the additional host logs that access would expose.

The optional Grafana dashboard reads metrics exported by Soju itself. It does
not add an HTTP server, background process, credential, or network listener to
soju-tui. Soju's `http+prometheus` listener is deliberately loopback-only and
does not provide application-level authentication. Keep it on `localhost`.
Metrics expose operational counts and, with PostgreSQL, can include upstream
IRC hostnames when Soju's built-in privacy threshold is met; treat them as
sensitive infrastructure data.
When metrics must cross a host boundary, use a reviewed authenticated TLS proxy
and network source policy, a forwarding listener bound only to an authenticated
encrypted tunnel between trusted peers, or a host-local Prometheus agent. Keep
Soju on loopback and never expose the raw exporter to an untrusted network.

The optional Grafana textfile helper is a separate, explicitly installed
read-only collector. It needs local admin-socket access and publishes only
aggregate counts. Keep its code, unit files, output directory, and all parent
directories administrator-owned; a writable helper or unit would give an
untrusted user the service account's access. Serve the textfile directory only
through a private exporter. The package includes examples as documentation and
does not activate them or grant permissions.
