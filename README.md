# Kuberfix

Локальный браузерный пульт Kubernetes. Один Go-бинарь со встроенным веб-интерфейсом читает kubeconfig, слушает `127.0.0.1` и открывает браузер.

Данные берутся из Kubernetes API: контексты, nodes, pods, workloads, conditions, events, metrics-server, Cilium и inventory. История нагрузки за 24 часа читается из Prometheus, если он есть в кластере. Приложение только читает кластер. Hubble пока не подключён, поэтому трафик честно показан как недоступный. ИИ-разбор подключается к OpenAI-совместимому провайдеру, ключ задаётся в окружении хоста.

## Интерфейс

Скриншоты ниже показывают демонстрационные данные.

| Обзор | Проблемы |
| --- | --- |
| ![Обзор кластера](docs/screenshots/overview.png) | ![Проблемы кластера](docs/screenshots/problems.png) |

## Установка

Homebrew:

```bash
brew install vasyakrg/tap/kuberfix
kuberfix
```

Linux, готовая сборка:

```bash
version=0.1.0
arch=amd64 # x86_64 -> amd64, aarch64 -> arm64
curl -fLO "https://github.com/vasyakrg/kuberfix/releases/download/v${version}/kuberfix_${version}_linux_${arch}.tar.gz"
tar -xzf "kuberfix_${version}_linux_${arch}.tar.gz"
sudo install -m 0755 kuberfix /usr/local/bin/kuberfix
kuberfix
```

Архивы для Linux и macOS (`amd64`, `arm64`) лежат в [GitHub Releases](https://github.com/vasyakrg/kuberfix/releases).

## Запуск

```bash
kuberfix
```

Бинарь выбирает свободный порт, печатает адрес и открывает его в браузере. Сервер слушает только loopback. Остановка — `Ctrl+C`.

Флаги:

- `-kubeconfig PATH` — свой kubeconfig; по умолчанию `KUBECONFIG` или `~/.kube/config`.
- `-port 17800` — фиксированный порт; по умолчанию `0` (свободный).
- `-no-open` — не открывать браузер; адрес печатается в stdout.
- `-version` — версия бинаря.

На Linux без графической сессии `xdg-open` недоступен: используйте `-no-open` и откройте напечатанный адрес через проброс порта.

## ИИ-разбор

Ключ и настройки ИИ задаются через переменные окружения. Это работает и локально, и на хосте.

- `KUBERFIX_AI_API_KEY` — ключ провайдера.
- `KUBERFIX_AI_BASE_URL` — базовый URL API; по умолчанию `https://api.openai.com/v1`. Можно указать полный путь до `/chat/completions`.
- `KUBERFIX_AI_MODEL` — модель; по умолчанию `gpt-4o-mini`.

На хосте задайте их перед запуском, например через systemd unit или профиль оболочки:

```bash
export KUBERFIX_AI_API_KEY=...
export KUBERFIX_AI_BASE_URL=https://openrouter.ai/api/v1
export KUBERFIX_AI_MODEL=...
kuberfix
```

Infisical — необязательный fallback: если `KUBERFIX_AI_API_KEY` не задан, kuberfix пытается прочитать настройки через Infisical CLI. Он не нужен, если ключ передан через env. Проект `kuberfix`, окружение `dev`, путь `/`. Для fallback нужен установленный и авторизованный `infisical`:

```bash
infisical login
kuberfix
```

Если ключ не задан или Infisical CLI недоступен, приложение всё равно запускается. Причина видна в боковой панели и панели разбора. Значения читаются при старте: после изменения переменных или секретов перезапустите kuberfix.

Поддерживается OpenAI-совместимый Chat Completions API; по умолчанию это OpenAI. Для другого провайдера, например OpenRouter, задайте `KUBERFIX_AI_BASE_URL` и `KUBERFIX_AI_MODEL`. Для локального сервера на loopback укажите его URL и любой непустой ключ.

Кнопка «Разобрать» есть у каждой проблемы. Кнопка «Спросить ИИ» в верхней панели открывает общий чат по всему кластеру, даже если проблем нет. В запрос входит снимок кластера: workloads, проблемы, события, предупреждения и история метрик, если она доступна. Для разбора одной проблемы в провайдер уходит только её контекст: описание, связанный workload, поды, условия, метрики и последние события. Полный доступ к кластеру и выполнение команд ИИ не получает. Ответ модели — рекомендация: проверяйте команды перед запуском.

kuberfix не пишет ключ на диск и не возвращает его через API. Ключ из env работает в production и локально; Infisical остаётся необязательным fallback. Для удалённого провайдера требуется HTTPS; HTTP разрешён только для loopback. Боковая панель показывает провайдера, модель и состояние настройки, а панель разбора предупреждает, что ответ сгенерирован ИИ.

## Разработка

Требования: [Task](https://taskfile.dev/) 3.x, Node.js 22+, Go 1.27+, доступ к Kubernetes API через kubeconfig. Для ИИ-разбора локально можно задать ключи через env. [Infisical CLI](https://infisical.com/docs/cli/overview) нужен только для необязательного fallback.

```bash
task setup       # npm ci
task build       # bin/kuberfix
task run         # собрать и открыть браузер
task test
task lint
task smoke
task dist        # релизные архивы в dist/
```

Для фронтенда с горячей перезагрузкой запустите два процесса:

```bash
task api                      # API на 127.0.0.1:17800
task web:dev                  # Vite на 127.0.0.1:5173
```

Все задачи и аргументы: `task --list`. `task build` и `task test` сами собирают фронтенд. `task smoke` проверяет `/healthz`, SPA-маршруты и 404 на отсутствующий asset.

## Релиз

Релиз публикуется по тегу:

```bash
task release -- 0.1.0
```

`task release` создаёт и пушит аннотированный тег. Рабочее дерево должно быть чистым. Формулу после релиза можно обновить вручную: `task tap -- 0.1.0`.

[.github/workflows/release.yml](.github/workflows/release.yml) собирает `kuberfix_<version>_<os>_<arch>.tar.gz` для Linux и macOS, создаёт GitHub Release с `checksums.txt` и обновляет формулу в `vasyakrg/homebrew-tap`. Для обновления тапа нужен секрет репозитория `HOMEBREW_TAP_TOKEN` с правом записи в тап.

[.github/workflows/ci.yml](.github/workflows/ci.yml) собирает фронтенд и проверяет сборку бинаря. Тесты, линт и smoke запускаются только локально.

## Что можно потрогать

- **Обзор** — пульс кластера, сигналы проблем, события, ёмкость и инвентарь. Трафик показывается только при подключённом Hubble. История нагрузки (CPU и память за 24 часа) показывается, если в кластере найден Prometheus.
- **Workloads** — реальные Deployment, StatefulSet, DaemonSet и Job: условия, поды, restarts, CPU и память из metrics-server.
- **Трафик** — при отсутствии Hubble показывает пустое состояние, без генерации и нулей вместо данных.
- **Проблемы** — сигналы, найденные по состоянию workloads, условиям, подам и узлам.
- **ИИ-разбор** — «Разобрать» у проблемы открывает диалог по ней, «Спросить ИИ» в верхней панели — общий диалог по кластеру; можно задавать уточняющие вопросы. Без ключа панель показывает инструкцию по настройке.
- **Контексты** — все контексты из kubeconfig; переключатель меняет кластер и перезапрашивает снимок.
- **Боковое меню** — сворачивается кнопкой на границе панели; состояние запоминается в `localStorage`. На узком экране меню становится нижней навигацией.

## Дизайн

- Одна тёмная тема: глубокий сине-зелёный фон, голубые и зелёные акценты, тёплый янтарный и красный только для статусов.
- Шрифты: Unbounded для заголовков и чисел, Golos Text для интерфейса, JetBrains Mono для данных. Все подключены локально через Fontsource, без CDN.
- Фавикон: `web/public/favicon.svg`, `favicon.ico` (16/32/48) и `apple-touch-icon.png`.
- Стили: `web/src/styles.css`.

## Структура

- [main.go](main.go) — запуск сервера и открытие браузера.
- [internal/cluster](internal/cluster) — чтение kubeconfig, Kubernetes API, metrics-server, истории Prometheus и расчёт проблем.
- [internal/ai](internal/ai) — OpenAI-совместимый клиент, настройки из env и необязательный fallback на Infisical, промпт и ограничение контекста.
- [internal/api](internal/api) — `/api/contexts`, `/api/snapshot`, `/api/ai` и `/api/ai/chat`.
- [internal/ui](internal/ui) — раздача встроенного SPA.
- [web](web) — React-интерфейс без mock-данных.
- [scripts/brew-tap.sh](scripts/brew-tap.sh) — локальное обновление формулы в тапе.
- [.github/workflows](.github/workflows) — CI и релиз.

## Ограничения прототипа

- Hubble Relay не подключён: потоки и метрики сети недоступны.
- ИИ-разбор работает только по снимку: логи, произвольные запросы к API и изменение кластера ему недоступны.
- Если ключ не задан через env и Infisical не настроен, ИИ-разбор недоступен; остальное приложение работает.
- История нагрузки показывает CPU и память за 24 часа из Prometheus: node_exporter или cAdvisor + kube-state-metrics. Если Prometheus не найден или метрик нет, панель показывает причину.
- История и снимки не сохраняются: каждый запрос читает кластер заново.
- Интерфейс рассчитан на ноутбук и десктоп; мобильная раскладка поддерживается, но не является приоритетом.
