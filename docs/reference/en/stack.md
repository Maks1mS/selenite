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

Show the saved compose.yml of a stack

Prints the exact compose.yml saved on the server, including for stopped stacks. Reads the stored file directly without contacting Podman. Requires the separate 'read' permission on the stack: 'get' covers only 'ps' and 'logs'.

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
