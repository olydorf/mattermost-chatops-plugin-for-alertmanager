# Mattermost ChatOps Plugin for Alertmanager

<img src="assets/alert-bot.svg" alt="" width="96" align="right">

A server-only Mattermost plugin that turns Prometheus Alertmanager webhooks into
chat-ops posts:

- **One post per alert** in the alert channel. It changes state in place:
  firing → acknowledged / silenced → resolved. Nothing is reposted.
- **Buttons** on open alerts: 👀 Acknowledge, 🔕 Silence 1h / 24h, 🔔 Unsilence.
  Only members of the alert channel can use them.
- **Thread replies** record who did what, and when the alert resolved.
- **Overview**: a pinned table of open alerts in its own channel, edited in
  place.

Posts come from the bot **Alert Bot** (`@alert-bot`), which the plugin creates.
Its profile picture (a white bell on Mattermost navy, `assets/alert-bot.svg`)
is compiled into the plugin and set at every start, so a picture changed by
hand is overwritten.
Requires Mattermost 11.7 or later; tested on 12.1 Team Edition.

## What the posts look like

Alert post in the alert channel (colour bar: red critical, orange warning, grey
silenced, green resolved):

```
🔴 Firing: RAM Usage: RAM over 90% on worker-02
│ 🔥 Firing: RAM Usage · RAM over 90% on worker-02      ← links to the alert rule
│ Checks ram usage                                      ← description annotation
│ Severity 🔴 critical      Folder Server Alerts
│ Since    26.11. 18:35
│ Status   👀 acknowledged by @alice at 26.11. 18:43
│ [🔕 Silence 1h] [🔕 Silence 24h]
```

A silenced alert shows `🔕 Silenced: …` in both lines, a second Status line
(`🔕 silenced by @alice until 26.11. 19:43`) and an 🔔 Unsilence button.

Overview in the overview channel, as a list (default):

```
🚨 Open alerts: 2 (1 critical)

• 🔴 Monitor down
  wiki.example.com is down
  since 26.11. 18:19 · 22m
  👀 alice 18:34
• 🟠 Disk Usage
  Disk 91% full on worker-02
  since 26.11. 16:56 · 2h 0m
  🔥 firing

Updated 26.11. 18:41
```

One short line per fact, so the lines don't wrap mid-way on a phone: alert
name, summary (left out when it equals the name), start and age, status. An
alert that is both acknowledged and silenced gets two status lines. Usernames
appear without `@`, so the overview mentions nobody.

or as a table (setting **Overview layout**), which is wider than a phone
screen in the mobile app:

```
🚨 Open alerts: 2 (1 critical)
|    | Alert          | Summary                   | Since              | Status           |
| 🔴 | Monitor down   | wiki.example.com is down  | 26.11. 18:19 (22m) | 👀 alice 18:34   |
| 🟠 | Disk Usage     | Disk 91% full on worker-02| 26.11. 16:56 (2h)  | 🔥 firing        |
```

Alerts are sorted by severity, then newest first; silenced alerts go last.
Each alert name links to its post.

Alertmanager fields used: the `alertname`, `severity` and `grafana_folder`
labels, and the `summary` and `description` annotations. Other labels aren't
shown.

## Setup

### 1. Channels

Create two channels in the team, e.g. `alerts` for the alert posts and
`alert-overview` for the overview. The bot joins both by itself. Team Edition
can't make a channel read-only, so with **Keep the overview channel clean**
(default on) the bot deletes every other post there: messages from people,
replies, and system messages such as "… joined the channel".

Mattermost notifies only on mentions by default. So the plugin adds
`@channel` to new alerts and to the "Resolved" reply (settings **Mention
@channel …**, default: critical alerts). For other alerts, people who want
them set the alert channel to notify on **all messages**. Edits don't notify,
so the overview channel stays quiet.

### 2. Install

Download `chatops-vX.Y.Z.tar.gz` from the
[releases](https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/releases)
(check it against `SHA256SUMS`), or build it with `./build.sh`. What changed
in each version is in [`CHANGELOG.md`](CHANGELOG.md). Then either:

- upload it in **System Console → Plugins → Plugin Management** (needs
  `PluginSettings.EnableUploads`), or
- extract it into the server's `plugins/` directory and restart Mattermost.

### 3. Settings

**System Console → Plugins → Mattermost ChatOps Plugin for Alertmanager**:

| Setting               | Example                    | Notes                                                                                     |
| --------------------- | -------------------------- | ----------------------------------------------------------------------------------------- |
| Team                  | `ops`                      | Team URL name                                                                             |
| Channel               | `alerts`                   | Channel URL name for the alert posts                                                      |
| Overview channel      | `alert-overview`           | Empty turns the overview off. Changing it moves the overview to the new channel.          |
| Overview layout       | `list`                     | `list` (two lines per alert, fits phones) or `table`                                      |
| Keep the overview channel clean | `true`            | Deletes every post in the overview channel except the overview. See [Behaviour](#behaviour). |
| Mention @channel on new alerts | `critical`        | `critical` (label `severity="critical"`), `all` or `none`. See [Notifications](#notifications). |
| Mention @channel when resolved | `critical`        | Same choices, for the "Resolved" reply in the alert's thread.                            |
| Webhook Token         | (generated)                | Secret Alertmanager sends as `Authorization: Bearer <token>`. Regenerating it breaks the receiver until its token is updated. Overridden by `CHATOPS_WEBHOOK_TOKEN` (below). |
| Alertmanager URL      | `http://alertmanager:9093` | Optional, see [Without an Alertmanager URL](#without-an-alertmanager-url). May include a path, e.g. behind a reverse proxy. |
| Alertmanager username | `chatops`                  | Optional. Basic auth user for the Alertmanager URL; the password comes from `CHATOPS_ALERTMANAGER_PASSWORD` (below). |
| Time zone             | `Europe/Berlin`            | IANA name, for the times in posts                                                         |

In `config.json` the keys are lowercase under
`PluginSettings.Plugins.chatops`: `teamname`, `channelname`,
`overviewchannelname`, `overviewlayout`, `keepoverviewchannelclean`,
`firingmention`, `resolvedmention`,
`webhooktoken`, `alertmanagerurl`, `alertmanagerusername`, `timezone`.

**Secrets from the environment.** Plugins inherit the Mattermost server's
environment, so the secrets can stay out of `config.json`:

| Variable                        | Use                                                                 |
| ------------------------------- | ------------------------------------------------------------------- |
| `CHATOPS_WEBHOOK_TOKEN`         | Webhook token; wins over the Webhook Token setting when set         |
| `CHATOPS_ALERTMANAGER_PASSWORD` | Basic auth password, sent only when Alertmanager username is set    |

Set them on the Mattermost container. Changing one takes a Mattermost restart.

### 4. Alertmanager receiver

```yaml
route:
  receiver: mattermost
  group_by: ["..."] # one notification per alert
receivers:
  - name: mattermost
    webhook_configs:
      - url: https://mm.example.org/plugins/chatops/webhook
        send_resolved: true
        http_config:
          authorization:
            credentials_file: /path/to/webhook-token # contains the Webhook Token
```

- `send_resolved: true` is required, or posts never turn resolved.
- Grouped notifications work too; the plugin handles each alert in them on its
  own.
- `repeat_interval` doesn't matter for the channel: repeats update the
  existing post only when its labels or annotations changed.
- The token goes only in the `Authorization` header. A token in the URL is
  refused: it would end up in the access logs of any reverse proxy.

## Behaviour

### Notifications

- **New alert:** with a matching setting, the post's first line ends in
  `@channel`, and every channel member is notified. It's at the end so the
  push preview starts with the alert itself.
- **Acknowledged or silenced:** the plugin redraws the post without
  `@channel`. Edits never notify, so this is silent, and the channel shows
  which alerts nobody has taken yet.
- **Resolved:** the original post is edited (silent); a reply in its thread
  carries `@channel` when the setting matches. It names the alert, since the
  notification shows only the reply:
  `✅ Resolved: Disk Usage: Disk 91% full on worker-02 · after 2h 0m · @channel`.
- **Repeats** from Alertmanager don't create posts, so they don't notify.
- Mentions inside attachments don't notify in Mattermost, so the mention is
  in the post text, not the card.
- People who mute the channel or ignore channel mentions get nothing.

### Alerts

- **Identity.** An alert is identified by Alertmanager's fingerprint (a hash of
  its labels). After it resolves, the same alert firing again gets a new post.
- **Who may click.** Any logged-in account could call the button URL, so the
  plugin acts only for members of the alert channel, and only on the alert
  whose post the button belongs to. Others get "Only members of the alert
  channel can do this".
- **Acknowledge** records who and when. It changes nothing in Alertmanager.
- **Silence** creates an Alertmanager silence matching all labels of that one
  alert, created by the clicking user. **Unsilence** expires it early.
- **Sync every 5 minutes** (with an Alertmanager URL):
  - resolves open alerts that Alertmanager hasn't held for 3 syncs in a row
    (≈15 minutes), e.g. when a resolve notification was lost (the post notes
    "no longer active in Alertmanager"). A single miss means nothing:
    Alertmanager forgets alerts on a restart until Grafana resends them a
    minute or two later;
  - posts alerts that are active in Alertmanager but unknown here or marked
    resolved, e.g. ones that fired before the plugin was installed or while
    it wasn't reached. They're posted like new alerts, `@channel` included.
    Silenced and inhibited alerts aren't;
  - when a silence created here runs out, resets the post and notes it in the
    thread.
- **Overview channel cleanup** (setting on): new posts in the overview channel
  are deleted right away, system messages included; the bot's own posts are
  kept, since a new overview arrives before its ID is stored. At plugin start
  and every 5 minutes a sweep deletes everything there except the current
  overview (up to 2,000 posts per sweep).
- **Plugin start** redraws open alert posts whose content changed, so format
  changes in an update reach existing posts. Unchanged posts aren't touched.
- **State** lives in the plugin's key-value store. Resolved alerts are kept for
  7 days so late button clicks still find them.
- **Overview size.** The table stays under Mattermost's default post size
  (16383 characters), roughly 60–100 rows. Beyond that it ends with
  "…and N more".

### Without an Alertmanager URL

The plugin needs Alertmanager's API only for silences and the sync. If
Alertmanager isn't reachable from the Mattermost server, leave the URL empty:

- the silence buttons don't appear;
- an alert whose resolve notification is lost stays open until it fires and
  resolves again, or is resolved by the sync once a URL is set.

### Limits

- **Single node.** State changes are serialised inside the plugin process.
  A Mattermost cluster with several app nodes isn't supported.
- **Webhook token.** The plugin authenticates webhooks only by the bearer
  token. Keep it out of logs and repos.
- **Markdown tables** can't hold line breaks, so the overview's status is
  shortened (`👀 alice 18:34 · 🔕 until 19:43`) in the table layout.

## Development

Requires Go 1.27.

```sh
go test ./...   # unit tests (rendering, sorting, size limit)
./build.sh      # dist/chatops-<version>.tar.gz with linux-amd64 and linux-arm64 binaries
```

`build.sh` sets `COPYFILE_DISABLE` and `--no-xattrs`: without them, macOS
`tar` adds `._*` entries that Mattermost rejects ("Unable to find manifest").

For an end-to-end test, run Mattermost and Alertmanager in Docker, point
Alertmanager's webhook at `http://mattermost:8065/plugins/chatops/webhook`,
upload the bundle and push test alerts to `POST /api/v2/alerts`. The
`mattermost-team-edition` image is amd64-only; on Apple Silicon set
`platform: linux/amd64`.

Code layout (`server/`):

| File              | Contents                                                       |
| ----------------- | -------------------------------------------------------------- |
| `plugin.go`       | Activation, bot, channel lookup, HTTP routes, 5-minute sync    |
| `webhook.go`      | Alertmanager webhook: firing / resolved handling               |
| `actions.go`      | Button handlers (acknowledge, silence, unsilence)              |
| `posts.go`        | Creating and updating alert posts, overview post, sync logic   |
| `assets/alert-bot.png` | Alert Bot's profile picture, rendered from `../assets/alert-bot.svg` |
| `render.go`       | Post and overview rendering (pure functions, unit-tested)      |
| `store.go`        | Alert records in the key-value store                           |
| `alertmanager.go` | Webhook payload types and Alertmanager API client              |

## CI and releases

The pipeline ([`.gitlab-ci.yml`](.gitlab-ci.yml)):

| Job        | When                                 | Does                                                                                   |
| ---------- | ------------------------------------ | -------------------------------------------------------------------------------------- |
| `gitleaks` | merge requests                       | Secret scan, from a shared template in our GitLab                                      |
| `test`     | merge requests, `main`, release tags | `gofmt` check, `go vet`, unit tests                                                    |
| `build`    | merge requests, `main`, release tags | `./build.sh`; the bundle is a job artifact for 30 days                                 |
| `github-release` | release tags                   | Checks the tag against `plugin.json` and takes the release notes from the version's section in `CHANGELOG.md` (fails if there is none), waits until the push mirror has brought the tag to GitHub, then creates the GitHub release with the bundle and `SHA256SUMS` |

To release:

1. In a merge request, bump `version` in [`plugin.json`](plugin.json) and
   turn the "Unreleased" section of [`CHANGELOG.md`](CHANGELOG.md) into a
   section for the new version, with its date and compare link. That section
   becomes the GitHub release notes; `./release-notes.sh <version>` shows them.
2. After the merge, tag `main` with `v<version>`, e.g. `v0.2.0`.
   `github-release` fails if the tag doesn't match `plugin.json`. Tags `v*` are protected:
   only Maintainers can create them.

**GitHub mirror.** Development happens in our GitLab;
[GitHub](https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager)
gets `main` and the tags through GitLab's push mirror (Settings → Repository →
Mirroring repositories, "Mirror only protected branches", authenticated by an
SSH deploy key with write access on the GitHub repository). GitHub rulesets
("Read-only mirror: branches" and "… tags") stop everyone else from creating,
updating or deleting branches and tags, admins included; only deploy keys
bypass them. That also blocks merging pull requests on GitHub.

`github-release` uses the CI variable `GITHUB_RELEASE_TOKEN`: a fine-grained
GitHub token for this repository only, with "Contents: read and write". It's
protected, so only pipelines of the protected `v*` tags get it. It expires on
19.12.2027; renew it before then.

GitHub's social preview image (Settings → General → Social preview, uploaded
by hand) is [`assets/social-preview.png`](assets/social-preview.png), rendered
from [`assets/social-preview.svg`](assets/social-preview.svg) with
`inkscape assets/social-preview.svg --export-type=png`. After changing the SVG,
export it again and upload the new PNG.

Renovate keeps the CI images and Go modules up to date
([`renovate.json`](renovate.json), which extends an internal shared preset).
The `golang` CI image and the `go` directive in `go.mod` are one group, so a Go
update changes both in the same merge request. All other minor, patch and
digest updates come together in one "non-major updates" merge request.

## Contributing

The GitHub repository is a read-only mirror; development happens in our own
GitLab. Issues and pull requests on GitHub are welcome: we review pull requests
on GitHub and merge them through our GitLab, from where the mirror brings them
back.

Please report security problems privately through
[GitHub's vulnerability reporting](https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/security/advisories/new),
not in a public issue.

## License

[Apache License 2.0](LICENSE). Copyright 2026 Studenten im Olympiazentrum e.V.

Developed and used by the IT team of Studenten im Olympiazentrum e.V.
([olydorf.com](https://olydorf.com)). We maintain it for our own use; no
support is promised.
