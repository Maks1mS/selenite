## `infra`

Управление секретами, томами, сетями и образами

```
ssh <server> infra <command> [command options]
```

### `infra secret`

Управление секретами podman

```
ssh <server> infra secret <command> [command options]
```

#### `infra secret create`

Создать секрет из stdin

```
ssh <server> infra secret create <name>
```

#### `infra secret list`

Показать секреты

```
ssh <server> infra secret list
```

#### `infra secret remove`

Удалить секрет

```
ssh <server> infra secret remove <name>
```

### `infra volume`

Управление томами podman

```
ssh <server> infra volume <command> [command options]
```

#### `infra volume list`

Показать тома

```
ssh <server> infra volume list
```

#### `infra volume export`

Экспортировать том в stdout потоком zstd

```
ssh <server> infra volume export <name>
```

#### `infra volume import`

Импортировать том из потока zstd в stdin

Создаёт том, если он не существует.

```
ssh <server> infra volume import <name>
```

#### `infra volume prune`

Удалить все неиспользуемые тома

```
ssh <server> infra volume prune
```

### `infra network`

Управление сетями podman

```
ssh <server> infra network <command> [command options]
```

#### `infra network list`

Показать сети

```
ssh <server> infra network list
```

#### `infra network create`

Создать сеть

```
ssh <server> infra network create <name> [options]
```

##### Параметры

| Флаг | Описание |
| --- | --- |
| `--driver`, `-d` | Драйвер для управления сетью |
| `--subnet` | Подсеть в формате CIDR |
| `--gateway` | Шлюз для подсети |
| `--internal` | Ограничить внешний доступ из этой сети |
| `--ipv6` | Включить поддержку IPv6 |


#### `infra network remove`

Удалить сеть

```
ssh <server> infra network remove <name>
```

#### `infra network inspect`

Показать подробности о сети

```
ssh <server> infra network inspect <name>
```

#### `infra network prune`

Удалить все неиспользуемые сети

```
ssh <server> infra network prune
```

### `infra image`

Управление образами контейнеров

```
ssh <server> infra image <command> [command options]
```

#### `infra image load`

Загрузить образ контейнера из архива образа в stdin

Читает из stdin архив образа, созданный 'docker save' или 'podman save' (поддерживаются архивы, сжатые gzip), и загружает его в локальное хранилище образов.

```
ssh <server> infra image load
```

#### `infra image list`

Показать образы контейнеров

```
ssh <server> infra image list
```

#### `infra image remove`

Удалить образ контейнера

```
ssh <server> infra image remove <name>
```

#### `infra image prune`

Удаляет висячие или неиспользуемые образы

```
ssh <server> infra image prune [options]
```

##### Параметры

| Флаг | Описание |
| --- | --- |
| `--all`, `-a` | Удалить все образы, не используемые контейнерами |
