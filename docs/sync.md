# Sync

Colophon can sync reading progress with PocketBook Cloud and with a KOReader
kosync server. The two options are independent. Local reading, bookmarks,
highlights, and notes work without either one.

## PocketBook Cloud

Sign in with your PocketBook email address and password in the app. Colophon
stores the session in `~/.config/colophon/config.json` with mode `0600`.

The session file holds these fields:

| Field | Meaning |
|-------|---------|
| `token` | Access token for PocketBook Cloud |
| `refresh_token` | Token used to renew the session |
| `provider` | Authentication provider ID |
| `provider_name` | Readable provider name |
| `shop_id` | PocketBook shop ID |
| `expires_at` | Session expiry time in UTC |

Colophon renews a stored session shortly before it expires when a refresh
token exists. The renewal window is 12 hours. A session without a refresh token
is not renewed.

With PocketBook Cloud, you can browse your Cloud library, open books, and keep
the reading position in step with other devices. The reader checks Cloud when
it opens a book with a Cloud link.

Open Settings with `S` to control Cloud behavior:

- **Cloud sync** turns progress sync on or off.
- **Cloud auto refresh** checks Cloud when you open a book.
- **Cloud timeout** sets the request timeout in seconds.

Press `C` in the reader to check Cloud manually. When the local position and
the Cloud position differ, Colophon shows both positions and their percentages.
Cloud is the first choice.

Signing out removes the saved tokens. Do not commit `config.json` to a
repository or share it with anyone.

## KOReader kosync

Colophon speaks the KOReader progress sync protocol. It works with the public
KOReader sync server and with self-hosted kosync servers.

Settings live in `~/.config/colophon/sync.json`. Colophon writes this file with
mode `0600` and does not touch your preferences or Cloud session.

### sync.json fields

```json
{
  "koreader_url": "https://sync.koreader.rocks",
  "koreader_user": "your-koreader-username",
  "koreader_key": "your-md5-key",
  "device_id": "your-device-id"
}
```

| Field | Required | Meaning |
|-------|----------|---------|
| `koreader_url` | No | Sync server base URL. Must be an `http` or `https` URL with a host |
| `koreader_user` | For sync | KOReader sync username |
| `koreader_key` | For sync | Lowercase hex MD5 digest of your KOReader password. Exactly 32 characters |
| `device_id` | No | ID for this Colophon install on the sync server |

### Server default

When `koreader_url` is empty, Colophon uses:

```text
https://sync.koreader.rocks
```

For a self-hosted server, set `koreader_url` to its base URL, for example
`https://kosync.example.com`. Leave out a trailing slash.

### Device ID

`device_id` identifies this Colophon install to the sync server. If the field
is missing, Colophon generates a random 16-byte hex ID on first use and saves
it in `sync.json`. You can also set your own value. Use a different value on
each machine so the server can tell the devices apart.

The device label Colophon sends with a progress record defaults to `colophon`.

### Authentication key

The kosync protocol uses an MD5 digest of your password as the auth key.
Colophon sends the value in the `X-Auth-Key` header. It does not send your
plain password. To compute the digest yourself:

```sh
# Linux
printf '%s' 'your-koreader-password' | md5sum

# macOS
md5 -q -s 'your-koreader-password'
```

Paste the lowercase 32-character result into `koreader_key`.

### Validation and enablement

- `koreader_key` must be 32 lowercase hex characters.
- `koreader_user` and `koreader_key` must be set together.
- Sync is enabled when `koreader_url`, `koreader_user`, and `koreader_key` are
  all non-empty.

Colophon uses the same username and password as the KOReader sync plugin. If
both readers use the same account, they can share reading positions for the
same book. Sync matches books with the KOReader document hash.

Do not commit `sync.json`. It holds your account key and device ID.
