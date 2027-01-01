# SSH command reference

```
ssh <server> [command [options]]
```

- [`stack`](stack.md) — Manage compose stacks
  - [`stack deploy`](stack.md#stack-deploy) — Create or update a stack from stdin (compose.yml)
  - [`stack list`](stack.md#stack-list) — List all stacks
  - [`stack show`](stack.md#stack-show) — Show stack configuration (compose.yml)
  - [`stack up`](stack.md#stack-up) — Start a stack
  - [`stack down`](stack.md#stack-down) — Stop a stack
  - [`stack remove`](stack.md#stack-remove) — Remove a stack
  - [`stack ps`](stack.md#stack-ps) — Show stack container status
  - [`stack logs`](stack.md#stack-logs) — Show stack logs
  - [`stack exec`](stack.md#stack-exec) — Run a command in a service container
  - [`stack cp`](stack.md#stack-cp) — Copy files and directories to or from a service container
- [`infra`](infra.md) — Manage secrets, volumes, networks and images
  - [`infra secret`](infra.md#infra-secret) — Manage podman secrets
    - [`infra secret create`](infra.md#infra-secret-create) — Create a secret from stdin
    - [`infra secret list`](infra.md#infra-secret-list) — List secrets
    - [`infra secret remove`](infra.md#infra-secret-remove) — Remove a secret
  - [`infra volume`](infra.md#infra-volume) — Manage podman volumes
    - [`infra volume list`](infra.md#infra-volume-list) — List volumes
    - [`infra volume export`](infra.md#infra-volume-export) — Export a volume to stdout as a zstd stream
    - [`infra volume import`](infra.md#infra-volume-import) — Import a volume from a zstd stream on stdin
    - [`infra volume prune`](infra.md#infra-volume-prune) — Remove all unused volumes
  - [`infra network`](infra.md#infra-network) — Manage podman networks
    - [`infra network list`](infra.md#infra-network-list) — List networks
    - [`infra network create`](infra.md#infra-network-create) — Create a network
    - [`infra network remove`](infra.md#infra-network-remove) — Remove a network
    - [`infra network inspect`](infra.md#infra-network-inspect) — Inspect a network
    - [`infra network prune`](infra.md#infra-network-prune) — Remove all unused networks
  - [`infra image`](infra.md#infra-image) — Manage container images
    - [`infra image load`](infra.md#infra-image-load) — Load a container image from an image archive on stdin
    - [`infra image list`](infra.md#infra-image-list) — List container images
    - [`infra image remove`](infra.md#infra-image-remove) — Remove a container image
    - [`infra image prune`](infra.md#infra-image-prune) — Removes dangling or unused images
- [`machine`](machine.md) — Manage machine lifecycle and configuration
  - [`machine logs`](machine.md#machine-logs) — Show system logs
  - [`machine dmesg`](machine.md#machine-dmesg) — Show kernel ring buffer messages
  - [`machine info`](machine.md#machine-info) — Show machine info
  - [`machine recover`](machine.md#machine-recover) — Restore normal operation after an emergency
  - [`machine reboot`](machine.md#machine-reboot) — Reboot the machine
  - [`machine upgrade`](machine.md#machine-upgrade) — Upgrade to the latest system image
  - [`machine rollback`](machine.md#machine-rollback) — Roll back to the previous system image
  - [`machine switch`](machine.md#machine-switch) — Switch to a different system image
  - [`machine config`](machine.md#machine-config) — Manage machine config
    - [`machine config apply`](machine.md#machine-config-apply) — Apply machine config from stdin
    - [`machine config patch`](machine.md#machine-config-patch) — Patch machine config from stdin
    - [`machine config show`](machine.md#machine-config-show) — Show the current machine config
- [`debug`](debug.md) — Start a privileged debug container
- [`provision`](provision.md) — Provision the machine on first boot

## Notation

- `<name>` — required argument, `[name]` — optional argument
- `...` — the argument may be repeated
- `[options]` — the flags listed under Options
