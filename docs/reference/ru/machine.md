# `machine`

Управление жизненным циклом и конфигурацией машины

```
ssh <server> machine <command> [command options]
```

## `machine logs`

Показать системные журналы

```
ssh <server> machine logs [<service>] [options]
```

### Параметры

| Флаг | Описание |
| --- | --- |
| `--lines`, `-n` | Количество строк для показа (-1 — все) (по умолчанию: 100) |
| `--follow`, `-f` | Следить за выводом журнала |


## `machine dmesg`

Показать сообщения кольцевого буфера ядра

```
ssh <server> machine dmesg [options]
```

### Параметры

| Флаг | Описание |
| --- | --- |
| `--ctime`, `-T` | Показывать время в удобочитаемом формате |
| `--level`, `-l` | Ограничить вывод указанными уровнями (например, err,warn) |
| `--follow`, `-w` | Ожидать новые сообщения |


## `machine info`

Показать сведения о машине

```
ssh <server> machine info
```

## `machine recover`

Восстановить работу машины после аварии

Выполните команду после устранения причины аварии. Если проверки пройдут успешно, машина вернётся в штатный режим и запустит контейнеры, остановленные во время аварии.

```
ssh <server> machine recover
```

## `machine reboot`

Перезагрузить машину

```
ssh <server> machine reboot
```

## `machine upgrade`

Обновить до последнего образа системы

Загружает новейший образ ОС с помощью bootc и подготавливает его к следующей загрузке. Выполните 'machine reboot', чтобы применить.

```
ssh <server> machine upgrade
```

## `machine rollback`

Откатиться на предыдущий образ системы

Возвращается к ранее подготовленному образу ОС. Выполните 'machine reboot', чтобы применить.

```
ssh <server> machine rollback
```

## `machine switch`

Переключиться на другой образ системы

Подготавливает указанный образ ОС к следующей загрузке. Выполните 'machine reboot', чтобы применить.

```
ssh <server> machine switch <image>
```

## `machine config`

Управление конфигурацией машины

```
ssh <server> machine config <command> [command options]
```

### `machine config apply`

Применить конфигурацию машины из stdin

```
ssh <server> machine config apply [options]
```

#### Параметры

| Флаг | Описание |
| --- | --- |
| `--reboot` | Перезагрузить после применения конфигурации |


### `machine config patch`

Изменить конфигурацию машины патчем из stdin

Применяет патчи из stdin к конфигурации машины. Каждый документ YAML должен быть merge-патчем по RFC 7396 или JSON Patch по RFC 6902. Документы разделяются '---' и применяются по порядку.

```
ssh <server> machine config patch [options]
```

#### Параметры

| Флаг | Описание |
| --- | --- |
| `--reboot` | Перезагрузить после применения патча |


### `machine config show`

Показать текущую конфигурацию машины

```
ssh <server> machine config show
```
