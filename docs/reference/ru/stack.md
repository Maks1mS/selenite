# `stack`

Управление стеками compose

```
ssh <server> stack <command> [command options]
```

## `stack deploy`

Создать или обновить стек из stdin (compose.yml)

Записывает compose.yml, прочитанный из stdin, и запускает стек. Если стек уже существует, он обновляется на месте.

```
ssh <server> stack deploy <name>
```

## `stack list`

Показать все стеки

```
ssh <server> stack list
```

## `stack show`

Показать конфигурацию стека (compose.yml)

```
ssh <server> stack show <name>
```

## `stack up`

Запустить стек

```
ssh <server> stack up <name>
```

## `stack down`

Остановить стек

```
ssh <server> stack down <name>
```

## `stack remove`

Удалить стек

```
ssh <server> stack remove <name>
```

## `stack ps`

Показать состояние контейнеров стека

```
ssh <server> stack ps <name>
```

## `stack logs`

Показать журналы стека

```
ssh <server> stack logs <name> [service] [options]
```

### Параметры

| Флаг | Описание |
| --- | --- |
| `--follow`, `-f` | Следить за выводом журнала |


## `stack exec`

Запустить команду в контейнере сервиса

Запускает команду в работающем контейнере сервиса.
Для интерактивного режима используйте `ssh -t`.
Требует права `invoke` для `stack/<name>`.

```
ssh <server> stack exec [options] <name> <service> <command> [args...]
```

### Параметры

| Флаг | Описание |
| --- | --- |
| `--user`, `-u` | Пользователь контейнера (имя или UID[:GID], 0 для root) |
| `--workdir`, `-w` | Рабочий каталог внутри контейнера |


### Примеры

```bash
ssh -t server stack exec myapp web sh
ssh -t server stack exec -u postgres myapp db psql
ssh server stack exec -w /app myapp web npm test
echo data | ssh server stack exec myapp web cat
```

## `stack cp`

Скопировать файлы и каталоги в контейнер сервиса или из него

Используйте `-` для потока tar и `сервис:путь` для пути в контейнере.
Загружайте данные в существующий каталог. Подключайтесь по SSH без терминала.
Требуется право `invoke` на `stack/<name>`.

```
ssh <server> stack cp <name> <source> <destination>
```

### Примеры

```bash
tar -cf - config.yml | ssh server stack cp myapp - web:/tmp
ssh server stack cp myapp web:/tmp/config.yml - | tar -xOf - > config.yml
tar -cf - data | ssh server stack cp myapp - web:/tmp
ssh server stack cp myapp web:/tmp/data - > data.tar
```
