# proton-mail-mcp

Unofficial MCP server for Proton Mail through Proton Bridge. Not affiliated with or endorsed by Proton AG.

Read-only unless `WRITE` or `SEND_TO` is set. Mail returns as plain text in an untrusted-data fence, with capped results and sizes.

## Tools

|Enabled by  |Tools                                                                                               |
|------------|----------------------------------------------------------------------------------------------------|
|Always      |`list_folders`, `search`, `get_message`, `get_attachment_metadata`, `get_attachment`                |
|`WRITE=true`|`mark_messages`, `move_messages`, `label_messages`, `create_folder`, `rename_folder`, `create_draft`|
|`SEND_TO`   |`send_message`                                                                                      |

## Login

Bridge needs a one-time interactive sign-in. State lives in `HOME` (`/data` in the bridge image). Mount a persistent volume there, writable by user 1000.

1. Start the bridge image with `setup-only sleep infinity`.
2. Exec into the container and run `bridge --cli`.
3. Sign in with the Proton account and complete two-factor authentication if asked.
4. Run `info` in the CLI. Note the IMAP username and Bridge password it shows. These are for this server, not the Proton account password.
5. In the CLI, run `cert export` with path `/tmp`. In the container, run `openssl x509 -in /tmp/cert.pem -noout -fingerprint -sha256`. Note the value after `=`. Then run `rm /tmp/*.pem`. The export also writes the private key.
6. Stop the setup container. Start Bridge with `--noninteractive` on the same volume.
7. Set the three values from steps 4 and 5 as the required variables below.

The entrypoint creates a passphrase-free GPG key and `pass` store on first start. The volume alone can unlock the mailbox. Protect it like the mailbox, including in backups.

## Configuration

Required:

- `PROTON_ADDRESS`: Proton account address.
- `BRIDGE_PASSWORD`: Bridge password from login step 4.
- `BRIDGE_TLS_FINGERPRINT`: SHA-256 of the Bridge certificate.

Optional:

- `WRITE`: `true` turns on the organise and draft tools.
- `SEND_TO`: comma-separated allowed recipients. An entry is an address, an `@domain` or `*`. If one recipient is not allowed, nothing is sent.
- `FROM_NAME`: sender display name.
- `BIND_ADDR`: listen address, `127.0.0.1` by default.
- `PORT`: listen port, `8080` by default.

Run this server and Bridge in the same network namespace, as sidecars. Bridge is fixed to `127.0.0.1`, IMAP 1143 and SMTP 1025, both STARTTLS. The certificate is checked before the password is sent.

## Security

The server has no authentication and binds loopback by default. Set `BIND_ADDR=0.0.0.0` only behind an authenticated gateway. Never expose the port directly. Anyone who can reach it can use all enabled tools.

Mail can hold instructions for the agent that reads it. With `SEND_TO=*`, such mail can make the agent send mail to anyone. List only trusted recipients.

No tool deletes mail for good. Move to Trash to delete.

Limits: 30 calls a minute, 20 sends and 200 moves an hour, 3 MiB per attachment download. Message ids stop working when the server restarts or the message moves.

`/healthz` returns 200 with cached IMAP state. `/readyz` returns 503 until IMAP login works.

## Bridge image

`ghcr.io/siutsin/proton-bridge` is an unofficial build of [Proton Mail Bridge](https://github.com/ProtonMail/proton-bridge), headless, no self-update, with patched Go module versions listed in `bridge/Dockerfile`. The tag is the upstream version. Upstream source is the commit in the image `org.opencontainers.image.revision` label, built with the Go module floors in `bridge/Dockerfile`. Packaging is `bridge/` in this repository at the attested commit. Rebuild with `docker build bridge`. Licence notices are in `/usr/share/doc/proton-bridge/` in the image.

IMAP and SMTP listen on loopback only. Never expose them.

## Third-party dependencies

- `golang.org/x/text`: the only Go module. Decodes Chinese, Japanese and other legacy charsets.
- [Proton Mail Bridge](https://github.com/ProtonMail/proton-bridge): upstream GPL-3.0-or-later, built with patched Go module versions in `bridge/Dockerfile`.
- Distroless `static-debian13`: wrapper runtime, CA certificates and tzdata only.
- Alpine 3.25: bridge runtime, with `gpg`, `gpg-agent`, `pass`, `libsecret` and `libfido2`.
- Go toolchain image: build only, not shipped.

Everything else is Go standard library or code in this repository, including the IMAP client and MIME reader.

## Development

```bash
mise install
make test
```

## Release

Push a signed `vX.Y.Z` tag on a commit from the default branch. The workflow publishes `ghcr.io/siutsin/proton-mail-mcp:X.Y.Z` for amd64 and arm64, with SBOM, provenance and attestation. Bridge image publishes from `master` when `bridge/` changes.

Verify: `gh attestation verify oci://ghcr.io/siutsin/proton-mail-mcp:X.Y.Z --repo siutsin/proton-mail-mcp`

## Licence

MIT for this repository. Bridge image is GPL-3.0-or-later, as upstream.
