# Jingle / Ad Insertion

Kast can automatically insert short audio clips — jingles, station IDs, ads — into an AutoDJ stream without interrupting the main playlist. Insertion is configured per mount.

## How It Works

You designate a playlist as the **jingle pool** for a mount. Kast picks tracks from this pool sequentially (cycling) and inserts them between regular playlist tracks whenever a trigger fires. Two triggers are available and both can be active simultaneously — whichever fires first wins, and both counters reset after each insertion.

| Trigger | Fires when |
|---------|-----------|
| **Every N tracks** | `N` regular tracks have played since the last jingle |
| **Every N minutes** | `N` minutes have elapsed since the last jingle |

Setting both means "insert after N tracks **or** N minutes, whichever comes first."

## Configuration

**Dashboard:** Open a mount → **Jingle Insertion**. Select a jingle playlist and set the frequency values. Leave both at 0 to disable.

**API** (via mount update):

```http
PATCH /api/mounts/:name
Authorization: Bearer <api_key>
Content-Type: application/json

{
  "jingle_playlist_id": "abc123",
  "jingle_every_tracks": 3,
  "jingle_every_minutes": 0
}
```

To disable insertion set both counts to 0 or clear `jingle_playlist_id`.

## Weekdays and Period

`PUT /api/mounts/:name/jingles` can limit the rule to some weekdays and to a period, with another rule for the rest of the time:

| Field | Meaning |
|-------|---------|
| `jingle_days` | Bitmask: 1 = Sunday, 2 = Monday, 4 = Tuesday … 64 = Saturday. 0 = every day |
| `jingle_timezone` | IANA timezone whose midnight starts a day (empty = UTC); independent of `server.timezone` |
| `jingle_from`, `jingle_until` | Start and end of the period, in Unix seconds (end not included). 0 = no limit on that side |
| `jingle_off_playlist_id`, `jingle_off_every_tracks`, `jingle_off_every_minutes` | The rule outside of those days or that period. No playlist = no jingles |

Leaving out `jingle_days` keeps the stored days, period and alternate playlist (below) while the playlist stays the same, and clears them when it changes. The rule switches at the first track picked after the change, and `/sync` predicts it.

## Announcements and Jingles Taking Turns

`jingle_alternate_playlist_id` (same endpoint, sent together with `jingle_days`; use `0` for every day) adds a second pool. Each insertion then comes from the other pool, starting with `jingle_playlist_id`. The WorkPlay portal uses it for announcements: the announcement is in the main playlist and the radio's jingles are the alternate one. With `jingle_every_tracks: 5`:

```
announcement → 5 songs → jingle 1 → 5 songs → announcement → 5 songs → jingle 2 → …
```

Both pools use the interval of the main rule. A track in both counts only as part of the main one, and when one pool has no tracks the other plays alone. The "off" rule has no alternate.

## Jingle Playlist

Any existing playlist can serve as the jingle pool. Only tracks present in the media library are eligible — missing paths are silently skipped. If the pool is empty after resolution, insertion is disabled for that session.

Tracks are played in a sequential cycle through the pool, starting at a random offset on each session start.

## Interaction with Scheduled Playlists

Jingle configuration is re-read before every track, so changes to the playlist, the frequency or the files take effect at the next track boundary, without restarting AutoDJ. When a [scheduled playlist](scheduled-playlists.md) activates a mount, it inherits the mount's current jingle settings.

## Webhook Events

Kast emits a webhook event each time a jingle plays. Webhooks with an empty events list (all events) will receive it; it is not yet subscribable by name.

```json
{
  "event": "autodj.jingle.played",
  "data": {
    "mount": "/radio",
    "id": 7,
    "title": "Station ID",
    "artist": "KAST FM",
    "duration_ms": 8000
  }
}
```
