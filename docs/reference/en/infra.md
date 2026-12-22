## `infra`

Manage secrets, volumes, networks and images

```
ssh <server> infra <command> [command options]
```

### `infra secret`

Manage podman secrets

```
ssh <server> infra secret <command> [command options]
```

#### `infra secret create`

Create a secret from stdin

```
ssh <server> infra secret create <name>
```

#### `infra secret list`

List secrets

```
ssh <server> infra secret list
```

#### `infra secret remove`

Remove a secret

```
ssh <server> infra secret remove <name>
```

### `infra volume`

Manage podman volumes

```
ssh <server> infra volume <command> [command options]
```

#### `infra volume list`

List volumes

```
ssh <server> infra volume list
```

#### `infra volume export`

Export a volume to stdout as a zstd stream

```
ssh <server> infra volume export <name>
```

#### `infra volume import`

Import a volume from a zstd stream on stdin

Creates the volume if it does not exist.

```
ssh <server> infra volume import <name>
```

#### `infra volume prune`

Remove all unused volumes

```
ssh <server> infra volume prune
```

### `infra network`

Manage podman networks

```
ssh <server> infra network <command> [command options]
```

#### `infra network list`

List networks

```
ssh <server> infra network list
```

#### `infra network create`

Create a network

```
ssh <server> infra network create <name> [options]
```

##### Options

| Flag | Description |
| --- | --- |
| `--driver`, `-d` | Driver to manage the network |
| `--subnet` | Subnet in CIDR format |
| `--gateway` | Gateway for the subnet |
| `--internal` | Restrict external access from this network |
| `--ipv6` | Enable IPv6 networking |


#### `infra network remove`

Remove a network

```
ssh <server> infra network remove <name>
```

#### `infra network inspect`

Inspect a network

```
ssh <server> infra network inspect <name>
```

#### `infra network prune`

Remove all unused networks

```
ssh <server> infra network prune
```

### `infra image`

Manage container images

```
ssh <server> infra image <command> [command options]
```

#### `infra image load`

Load a container image from an image archive on stdin

Reads an image archive produced by 'docker save' or 'podman save' (gzip-compressed archives are supported) from stdin and loads it into the local image storage.

```
ssh <server> infra image load
```

#### `infra image list`

List container images

```
ssh <server> infra image list
```

#### `infra image remove`

Remove a container image

```
ssh <server> infra image remove <name>
```

#### `infra image prune`

Removes dangling or unused images

```
ssh <server> infra image prune [options]
```

##### Options

| Flag | Description |
| --- | --- |
| `--all`, `-a` | Remove all images not used by a container |
