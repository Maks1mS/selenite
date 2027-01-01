# `stack`

Manage compose stacks

```
ssh <server> stack <command> [command options]
```

## `stack deploy`

Create or update a stack from stdin (compose.yml)

Writes the compose.yml read from stdin and brings the stack up. If the stack already exists, it is updated in place.

```
ssh <server> stack deploy <name>
```

## `stack list`

List all stacks

```
ssh <server> stack list
```

## `stack show`

Show stack configuration (compose.yml)

```
ssh <server> stack show <name>
```

## `stack up`

Start a stack

```
ssh <server> stack up <name>
```

## `stack down`

Stop a stack

```
ssh <server> stack down <name>
```

## `stack remove`

Remove a stack

```
ssh <server> stack remove <name>
```

## `stack ps`

Show stack container status

```
ssh <server> stack ps <name>
```

## `stack logs`

Show stack logs

```
ssh <server> stack logs <name> [service] [options]
```

### Options

| Flag | Description |
| --- | --- |
| `--follow`, `-f` | Follow log output |


## `stack exec`

Run a command in a service container

Runs a command in a running service container.
Use `ssh -t` for an interactive session.
Requires the `invoke` permission on `stack/<name>`.

```
ssh <server> stack exec [options] <name> <service> <command> [args...]
```

### Options

| Flag | Description |
| --- | --- |
| `--user`, `-u` | Container user (name or UID[:GID], 0 for root) |
| `--workdir`, `-w` | Working directory inside the container |


### Examples

```bash
ssh -t server stack exec myapp web sh
ssh -t server stack exec -u postgres myapp db psql
ssh server stack exec -w /app myapp web npm test
echo data | ssh server stack exec myapp web cat
```

## `stack cp`

Copy files and directories to or from a service container

Use `-` for a tar stream and `service:path` for the container path.
Upload to an existing directory. Use SSH without a terminal.
Requires the `invoke` permission on `stack/<name>`.

```
ssh <server> stack cp <name> <source> <destination>
```

### Examples

```bash
tar -cf - config.yml | ssh server stack cp myapp - web:/tmp
ssh server stack cp myapp web:/tmp/config.yml - | tar -xOf - > config.yml
tar -cf - data | ssh server stack cp myapp - web:/tmp
ssh server stack cp myapp web:/tmp/data - > data.tar
```
