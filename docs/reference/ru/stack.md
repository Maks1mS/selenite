## `stack`

Управление стеками compose

```
ssh <server> stack <command> [command options]
```

### `stack deploy`

Создать или обновить стек из stdin (compose.yml)

Записывает compose.yml, прочитанный из stdin, и запускает стек. Если стек уже существует, он обновляется на месте.

```
ssh <server> stack deploy <name>
```

### `stack list`

Показать все стеки

```
ssh <server> stack list
```

### `stack up`

Запустить стек

```
ssh <server> stack up <name>
```

### `stack down`

Остановить стек

```
ssh <server> stack down <name>
```

### `stack remove`

Удалить стек

```
ssh <server> stack remove <name>
```

### `stack ps`

Показать состояние контейнеров стека

```
ssh <server> stack ps <name>
```

### `stack logs`

Показать журналы стека

```
ssh <server> stack logs <name> [service] [options]
```

#### Параметры

| Флаг | Описание |
| --- | --- |
| `--follow`, `-f` | Следить за выводом журнала |
