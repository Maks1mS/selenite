## `stack`

Manage compose stacks

```
ssh <server> stack <command> [command options]
```

### `stack deploy`

Create or update a stack from stdin (compose.yml)

Writes the compose.yml read from stdin and brings the stack up. If the stack already exists, it is updated in place.

```
ssh <server> stack deploy <name>
```

### `stack list`

List all stacks

```
ssh <server> stack list
```

### `stack up`

Start a stack

```
ssh <server> stack up <name>
```

### `stack down`

Stop a stack

```
ssh <server> stack down <name>
```

### `stack remove`

Remove a stack

```
ssh <server> stack remove <name>
```

### `stack ps`

Show stack container status

```
ssh <server> stack ps <name>
```

### `stack logs`

Show stack logs

```
ssh <server> stack logs <name> [service] [options]
```

#### Options

| Flag | Description |
| --- | --- |
| `--follow`, `-f` | Follow log output |
