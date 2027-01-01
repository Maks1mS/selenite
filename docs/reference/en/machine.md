# `machine`

Manage machine lifecycle and configuration

```
ssh <server> machine <command> [command options]
```

## `machine logs`

Show system logs

```
ssh <server> machine logs [<service>] [options]
```

### Options

| Flag | Description |
| --- | --- |
| `--lines`, `-n` | Number of lines to show (-1 for all) (default: 100) |
| `--follow`, `-f` | Follow log output |


## `machine dmesg`

Show kernel ring buffer messages

```
ssh <server> machine dmesg [options]
```

### Options

| Flag | Description |
| --- | --- |
| `--ctime`, `-T` | Print human readable timestamps |
| `--level`, `-l` | Restrict output to given levels (e.g. err,warn) |
| `--follow`, `-w` | Wait for new messages |


## `machine info`

Show machine info

```
ssh <server> machine info
```

## `machine recover`

Restore normal operation after an emergency

Run this command after resolving the cause of the emergency. If recovery checks pass, the machine resumes normal operation and starts the containers it stopped during the emergency.

```
ssh <server> machine recover
```

## `machine reboot`

Reboot the machine

```
ssh <server> machine reboot
```

## `machine upgrade`

Upgrade to the latest system image

Pulls the newest OS image with bootc and stages it for the next boot. Run 'machine reboot' to apply it.

```
ssh <server> machine upgrade
```

## `machine rollback`

Roll back to the previous system image

Switches back to the previously staged OS image. Run 'machine reboot' to apply it.

```
ssh <server> machine rollback
```

## `machine switch`

Switch to a different system image

Stages the given OS image for the next boot. Run 'machine reboot' to apply it.

```
ssh <server> machine switch <image>
```

## `machine config`

Manage machine config

```
ssh <server> machine config <command> [command options]
```

### `machine config apply`

Apply machine config from stdin

```
ssh <server> machine config apply [options]
```

#### Options

| Flag | Description |
| --- | --- |
| `--reboot` | Reboot after the config is applied |


### `machine config patch`

Patch machine config from stdin

Applies patches read from stdin to the machine config. Each YAML document must be an RFC 7396 merge patch or an RFC 6902 JSON Patch. Documents are separated by '---' and applied in order.

```
ssh <server> machine config patch [options]
```

#### Options

| Flag | Description |
| --- | --- |
| `--reboot` | Reboot after the patch is applied |


### `machine config show`

Show the current machine config

```
ssh <server> machine config show
```
