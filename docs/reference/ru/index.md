# Справочник SSH-команд

```
ssh <server> [command [options]]
```

- [`stack`](stack.md) — Управление стеками compose
  - [`stack deploy`](stack.md#stack-deploy) — Создать или обновить стек из stdin (compose.yml)
  - [`stack list`](stack.md#stack-list) — Показать все стеки
  - [`stack show`](stack.md#stack-show) — Показать конфигурацию стека (compose.yml)
  - [`stack up`](stack.md#stack-up) — Запустить стек
  - [`stack down`](stack.md#stack-down) — Остановить стек
  - [`stack remove`](stack.md#stack-remove) — Удалить стек
  - [`stack ps`](stack.md#stack-ps) — Показать состояние контейнеров стека
  - [`stack logs`](stack.md#stack-logs) — Показать журналы стека
  - [`stack exec`](stack.md#stack-exec) — Запустить команду в контейнере сервиса
  - [`stack cp`](stack.md#stack-cp) — Скопировать файлы и каталоги в контейнер сервиса или из него
- [`infra`](infra.md) — Управление секретами, томами, сетями и образами
  - [`infra secret`](infra.md#infra-secret) — Управление секретами podman
    - [`infra secret create`](infra.md#infra-secret-create) — Создать секрет из stdin
    - [`infra secret list`](infra.md#infra-secret-list) — Показать секреты
    - [`infra secret remove`](infra.md#infra-secret-remove) — Удалить секрет
  - [`infra volume`](infra.md#infra-volume) — Управление томами podman
    - [`infra volume list`](infra.md#infra-volume-list) — Показать тома
    - [`infra volume export`](infra.md#infra-volume-export) — Экспортировать том в stdout потоком zstd
    - [`infra volume import`](infra.md#infra-volume-import) — Импортировать том из потока zstd в stdin
    - [`infra volume prune`](infra.md#infra-volume-prune) — Удалить все неиспользуемые тома
  - [`infra network`](infra.md#infra-network) — Управление сетями podman
    - [`infra network list`](infra.md#infra-network-list) — Показать сети
    - [`infra network create`](infra.md#infra-network-create) — Создать сеть
    - [`infra network remove`](infra.md#infra-network-remove) — Удалить сеть
    - [`infra network inspect`](infra.md#infra-network-inspect) — Показать подробности о сети
    - [`infra network prune`](infra.md#infra-network-prune) — Удалить все неиспользуемые сети
  - [`infra image`](infra.md#infra-image) — Управление образами контейнеров
    - [`infra image load`](infra.md#infra-image-load) — Загрузить образ контейнера из архива образа в stdin
    - [`infra image list`](infra.md#infra-image-list) — Показать образы контейнеров
    - [`infra image remove`](infra.md#infra-image-remove) — Удалить образ контейнера
    - [`infra image prune`](infra.md#infra-image-prune) — Удаляет висячие или неиспользуемые образы
- [`machine`](machine.md) — Управление жизненным циклом и конфигурацией машины
  - [`machine logs`](machine.md#machine-logs) — Показать системные журналы
  - [`machine dmesg`](machine.md#machine-dmesg) — Показать сообщения кольцевого буфера ядра
  - [`machine info`](machine.md#machine-info) — Показать сведения о машине
  - [`machine recover`](machine.md#machine-recover) — Восстановить работу машины после аварии
  - [`machine reboot`](machine.md#machine-reboot) — Перезагрузить машину
  - [`machine upgrade`](machine.md#machine-upgrade) — Обновить до последнего образа системы
  - [`machine rollback`](machine.md#machine-rollback) — Откатиться на предыдущий образ системы
  - [`machine switch`](machine.md#machine-switch) — Переключиться на другой образ системы
  - [`machine config`](machine.md#machine-config) — Управление конфигурацией машины
    - [`machine config apply`](machine.md#machine-config-apply) — Применить конфигурацию машины из stdin
    - [`machine config patch`](machine.md#machine-config-patch) — Изменить конфигурацию машины патчем из stdin
    - [`machine config show`](machine.md#machine-config-show) — Показать текущую конфигурацию машины
- [`debug`](debug.md) — Запустить привилегированный контейнер для отладки
- [`provision`](provision.md) — Подготовить машину при первой загрузке

## Обозначения

- `<name>` — обязательный аргумент, `[name]` — необязательный
- `...` — аргумент может быть указан несколько раз
- `[options]` — флаги команды, перечисленные в разделе «Параметры»
