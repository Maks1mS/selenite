# Contributing

We welcome bug reports, feature suggestions and code contributions.

## Prerequisites

- [Go](https://go.dev/)
- [Task](https://taskfile.dev/)
- [pre-commit](https://pre-commit.com/)

## Quick start

1. Clone the repository.
2. Install hooks:
   ```bash
   pre-commit install
   ```

## Checks and tests

Common `task` commands used in the project:

| Command | Purpose |
|---------|---------|
| `task fmt` | Auto-fix code style |
| `task test-unit` | Run unit tests |
| `task test-integration` | Run integration tests |
| `task test-e2e` | Run e2e tests |
| `task test-golden-update` | Regenerate dashboard golden files after an intended UI change |
| `task mocks` | Regenerate testify mocks with mockery |
| `task i18n` | Extract translatable strings and update PO catalogs |
| `task docs` | Generate the SSH command reference into `docs/reference` |
| `task docs-check` | Check that the generated docs are up to date |
| `task license-headers-fix` | Add MPL-2.0 license headers |
| `task license-check` | Check dependency licenses |

Other commands can be viewed by running:

```shell
task
```

## Translations

User-facing strings of the SSH commands are marked in code with `tr.Get("...")`
and translated with [gotext](https://github.com/leonelquinteros/gotext).

- Source strings are extracted into `internal/i18n/selenite.pot`, translations
  live in `internal/i18n/po/<lang>/selenite.po`.
- After adding or changing strings, run `task i18n` (requires the gettext
  tools) and update the catalogs.
- The language of the SSH output is selected from the session environment
  (`LC_ALL`, `LC_MESSAGES`, `LANG`); untranslated strings are shown in English.

## Documentation

The SSH command reference for the documentation site is generated from the CLI
definitions into `docs/reference/` with `task docs` and imported by the
[selenite-docs](https://altlinux.space/alt-atomic/selenite-docs) repository.
Do not edit these files by hand.

## Development

For quick debugging, you can spin up a local VM:

```bash
task dev:start-vm dev:provision
task dev:ssh -- machine info
```

## AI usage

AI tools may be used to help write code, but you are responsible for the result:

- Do not submit code you do not fully understand.
- Issues and pull request messages should be written by you. Using AI for
  grammar or spell checking (without significant changes) is fine, but do
  not generate entire messages with AI.

## License

All contributions are released under the [MPL-2.0](LICENSE) license.
