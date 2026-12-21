# Changelog

All notable changes to the plugin. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/); before 1.0, a minor version may
change behaviour.

## [Unreleased]

### Changed

- Releases are published on GitHub only.
- GitHub release notes list the version's changes from this changelog.

## [0.6.1] - 2026-12-18

### Fixed

- The release pipeline couldn't publish v0.6.0 on GitHub. No change to the
  plugin itself.

## [0.6.0] - 2026-12-18

### Changed

- New display name "Mattermost ChatOps Plugin for Alertmanager". The plugin ID
  stays `chatops`, so the webhook URL, the settings and the stored alerts
  don't change.
- Published under the Apache License 2.0; the bundle contains `LICENSE` and
  `NOTICE`.
- First release on GitHub.

## [0.5.2] - 2026-12-03

### Changed

- The "Resolved" reply in an alert's thread starts with the alert's name and
  summary, so its notification says which alert resolved.
- When an alert's summary equals its name, posts show the name only once.

## [0.5.1] - 2026-12-01

### Fixed

- The sync no longer resolves every open alert after an Alertmanager restart,
  when Alertmanager briefly holds no alerts. An alert counts as gone only
  after 3 syncs in a row without it (about 15 minutes).

### Added

- The sync posts alerts that are active in Alertmanager but unknown to the
  plugin or marked resolved, e.g. ones that fired before the plugin was
  installed. Silenced and inhibited alerts aren't posted.

## [0.5.0] - 2026-12-01

### Added

- Setting "Keep the overview channel clean" (default on): deletes every post
  in the overview channel except the overview, system messages included.

## [0.4.1] - 2026-12-01

### Added

- Alert Bot has a profile picture, a white bell on navy, set at every start.

## [0.4.0] - 2026-12-01

### Added

- Settings "Mention @channel on new alerts" and "Mention @channel when
  resolved": `critical` (default), `all` or `none`. The mention on a new
  alert drops out once someone acknowledges or silences it.

## [0.3.2] - 2026-11-30

### Security

- Only members of the alert channel can use the buttons, and only on the
  alert's own post. Before, any logged-in account could acknowledge, silence
  or unsilence an alert.
- The webhook token is accepted only as `Authorization: Bearer <token>`; a
  token in the URL is refused, since reverse proxies log URLs. Update an
  Alertmanager receiver that sends `?token=`.

## [0.3.1] - 2026-11-29

### Changed

- Overview list: up to four short lines per alert (name, summary, since,
  status), which don't wrap on phones. Usernames appear without `@`, so the
  overview mentions nobody.

## [0.3.0] - 2026-11-29

### Added

- Setting "Overview layout": `list` (new default, fits phone screens) or
  `table`.

## [0.2.0] - 2026-11-27

### Added

- The environment variable `CHATOPS_WEBHOOK_TOKEN` overrides the Webhook Token
  setting, so the secret can stay out of `config.json`.
- Setting "Alertmanager username": basic auth towards Alertmanager, with the
  password from `CHATOPS_ALERTMANAGER_PASSWORD`.

## [0.1.0] - 2026-11-26

### Added

- One post per alert, changing state in place: firing, acknowledged,
  silenced, resolved. Repeat notifications don't create posts.
- Buttons: Acknowledge, Silence 1h / 24h, Unsilence (Alertmanager silences).
- Thread replies record who did what, and when the alert resolved.
- A pinned overview of open alerts in its own channel.
- A sync with Alertmanager every 5 minutes: resolves alerts whose resolve
  notification was lost and resets expired silences.

[Unreleased]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.6.1...HEAD
[0.6.1]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.5.2...v0.6.0
[0.5.2]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.5.1...v0.5.2
[0.5.1]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.3.2...v0.4.0
[0.3.2]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/olydorf/mattermost-chatops-plugin-for-alertmanager/tree/v0.1.0
