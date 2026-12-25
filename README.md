# proton-mail-mcp

MCP server for Proton Mail through Proton Bridge on loopback. It is read-only unless `WRITE` or `SEND_TO` is set. Mail text comes back as plain text inside an untrusted-data fence, with capped results and sizes.

## Tools

| Enabled by   | Tools                                                                                                |
|--------------|------------------------------------------------------------------------------------------------------|
| Always       | `list_folders`, `search`, `get_message`, `get_attachment_metadata`, `get_attachment`                 |
| `WRITE=true` | `mark_messages`, `move_messages`, `label_messages`, `create_folder`, `rename_folder`, `create_draft` |
| `SEND_TO`    | `send_message`                                                                                       |

## Configuration

Required environment variables:

- `PROTON_ADDRESS`: address of the Proton account.
- `BRIDGE_PASSWORD`: password that Bridge gives for the account.
- `BRIDGE_TLS_FINGERPRINT`: SHA-256 of the Bridge certificate, which IMAP and SMTP share.

Optional environment variables:

- `WRITE`: `true` turns on the organise and draft tools.
- `SEND_TO`: comma-separated list of allowed recipients. An entry is an address, an `@domain` or `*`. If one recipient is not allowed, nothing is sent. A bad entry stops the server at start.
- `FROM_NAME`: display name of the sender.
- `BIND_ADDR`: address to listen on, `127.0.0.1` by default. Read [Security](#security) before you change it.
- `PORT`: port to listen on, `8080` by default.

Bridge is fixed to `127.0.0.1`, IMAP on 1143 and SMTP on 1025. Both use STARTTLS, and the certificate is checked before the password is sent.

## Security

Mail can hold instructions for the agent that reads it. With `SEND_TO=*`, such a mail can make the agent send your mail to anyone, so list only recipients that you trust.

The server has no authentication of its own and binds loopback (`127.0.0.1`) by default. Set `BIND_ADDR=0.0.0.0` only behind a gated route, such as an authenticated gateway. Never expose the port directly. Anyone who can reach it can use all enabled tools. The server answers a request to `/mcp` that has an `Origin` header with 403, so web pages in a browser cannot use the tools.

No tool deletes mail for good. To delete, move the message to Trash. Bridge deletes a message when it leaves its last folder, so the server refuses moves that can cause this, for example from All Mail or a label.

## Limits

- 30 calls a minute.
- 20 sent messages and 200 moved messages an hour.
- 3 MiB for each downloaded attachment, 4 MiB for each request and 5 MiB for a forwarded message.

If an address line is too long to show, the server leaves out the names and shows the addresses, so a long name cannot hide the real sender. If it cannot read the addresses, it shows `[address cannot be read]`.

Message ids stop working when the server restarts or the message moves.

## Health

`/healthz` always returns 200 with cached IMAP state in its body, refreshed in the background once a minute. `/readyz` returns 503 until IMAP login works.

## Search

Bridge only matches raw message bytes, so the server itself matches a query with non-ASCII text against the decoded text of the newest 2000 messages in the date window. It reads the first 512 KiB of each one. The server also matches the `from`, `to` and `subject` terms.

An ASCII query goes to Bridge. It misses text that a line break splits in the source, which is more likely for phrases and long numbers in Chinese or Japanese mail.

## Development

The server is written in Go, and its image uses a distroless base. The only module is `golang.org/x/text`, which decodes Chinese, Japanese and other legacy charsets. An unknown charset, such as UTF-7 or ISO-2022-KR, shows an `[unsupported charset x]` note in the body.

The command is in `cmd/proton-mail-mcp`. `internal/mcp` holds the server, its tools and the Bridge client, and `internal/message` reads raw mail.

Install [mise](https://mise.jdx.dev), then run in the repository root:

```bash
mise install
make test
```

To check only the Go code, run `make lint-go test-go`.

## Release

Choose an unused version and a commit on the default branch. For example, run `git tag -s v1.2.3 <commit> -m v1.2.3` and `git push origin refs/tags/v1.2.3`. The workflow scans both platforms and publishes `ghcr.io/siutsin/proton-mail-mcp` as `1.2.3`. Only the highest version gets `latest`. If the version exists, the workflow fails.

To verify the signed build attestation, run `gh attestation verify oci://ghcr.io/siutsin/proton-mail-mcp:1.2.3 --repo siutsin/proton-mail-mcp`.

## Licence

MIT
