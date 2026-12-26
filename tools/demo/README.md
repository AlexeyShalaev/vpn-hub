# tools/demo — демо-данные, скриншоты и промо-ролик

Воспроизводимая генерация маркетинговых материалов VPN Hub из **синтетических** данных
(никаких реальных серверов/пользователей). Всё гоняется на изолированной БД `vpnhub_demo` —
реальные данные не затрагиваются.

```
tools/demo/
├── seed_demo.py            # синтетические данные: серверы, протоколы, трафик, метрики, финансы…
├── run-demo-backend.sh     # изолированный demo-инстанс (vpnhub_demo + backend, monitor/sync off)
├── screenshots/capture.mjs # обход всех экранов → docs/assets/screenshots/*.png
└── reel/                   # промо-ролик
    ├── gen-assets.mjs      #   фон/маска/тень для «плавающего окна» (Playwright-скриншоты)
    ├── record.mjs          #   ХОРЕОГРАФИЯ тура: сцены, титры, подписи, курсор  ← правится здесь
    └── compose.sh          #   ffmpeg: окно на градиенте + тень → docs/assets/reel/{reel.mp4,reel.gif}
```

## Требования

- Локальный Postgres: `make db-up` (контейнер `vpnhub-pg` на :5433).
- `uv` (backend), Node.js, **ffmpeg** (`brew install ffmpeg`).
- Разово: зависимости Playwright
  ```sh
  cd tools/demo && npm install && npx playwright install chromium
  ```

## Как запустить

Два терминала.

**Терминал 1 — демо-инстанс** (создаст `vpnhub_demo`, засеет синтетику, поднимет backend :8000):
```sh
make demo-up          # = ./tools/demo/run-demo-backend.sh
```

**Терминал 2 — материалы:**
```sh
make screenshots      # 22 скрина RU/светлая тема → docs/assets/screenshots/, 2 тёмных → docs/assets/site/
make reel             # промо-ролик → docs/assets/reel/reel.mp4 + reel.gif
```

Логин на демо-инстансе: `+7 999 000 01 01` / `DemoPass123!`.

**На английском** (интерфейс, имена, города; логин `+1 202 555 0101`) — та же пара команд с `DEMO_LANG=en`,
снимки попадут в `docs-en/assets/screenshots/`:
```sh
make demo-up DEMO_LANG=en
make screenshots DEMO_LANG=en
```

Интерфейс берётся из статики backend: сначала `make front-build`. Другой Postgres — `PG_CONTAINER` и `PG_PORT`,
другой порт — `PORT` у `demo-up` и `BASE=http://127.0.0.1:<порт>` у `screenshots`. `app.png` (приложение)
и `diagnostics-*.png` эти команды не снимают, про вторые — [ниже](#diagnostics).

## Как переделать анимацию ролика

Вся хореография — в [`reel/record.mjs`](reel/record.mjs):

- **сцены** — массив вызовов `scene(page, url)` + `caption()` / `cursorTo()` / `highlight()` / `titleCard()`;
- **подписи** — текст в `caption(...)`; **тайминги** — `sleep(ms)`;
- **титр/аутро** — `titleCard(title, sub, url, ms)`;
- **вид «окна»** (градиент, скругление, тень) — [`reel/gen-assets.mjs`](reel/gen-assets.mjs);
- **кодек/размер/тайминг GIF** — [`reel/compose.sh`](reel/compose.sh).

Правки в `record.mjs` не требуют перегенерации ассетов:
```sh
node reel/record.mjs && bash reel/compose.sh
```

Анимация делается через `page.evaluate` + Web Animations API — так она обходит CSP приложения
(`script-src 'self'` не даёт инжектить `<script>`; `evaluate` выполняется в изолированном мире).

## Промежуточные файлы

`reel/.build/` (запись `*.webm`, ассеты `*.png`) и `node_modules/` — в `.gitignore`.
В репозитории лежит только итог: `docs/assets/reel/reel.mp4` и `reel.gif`.

## Диагностика на четырёх тестовых серверах {#diagnostics}

Сценарий работает со **собранным** интерфейсом и не требует backend, PostgreSQL, SSH, секретов
или VPN. Playwright запускает Chromium без доступа в сеть (`offline`, все имена резолвятся
в `NOTFOUND`). Запросы к `127.0.0.1` получают ответы из синтетических фикстур в самом скрипте.
Любой запрос к другому адресу, не-GET запрос или неизвестный ресурс прерывает проверку.

Из корня репозитория, Node.js 22.12+:

```sh
npm ci --prefix frontend
npm install --prefix tools/demo
npm --prefix tools/demo exec -- playwright install chromium   # или DEMO_CHROME=<путь к Chrome/Edge>
npm run build --prefix frontend
node tools/demo/screenshots/diagnostics.mjs
```

Переменные: `DEMO_CHROME` — путь к установленному Chromium-браузеру вместо скачанного,
`DEMO_OUT` — каталог снимков (по умолчанию `tools/demo/.build/diagnostics/`),
`PLAYWRIGHT_LIB` — путь к пакету `playwright`, если он установлен не в `tools/demo`,
`DEMO_LANG=en` — всё на английском.

В документации лежат три снимка: `wide-demo2-map` → `diagnostics-map`, `wide-demo3-transfer` →
`diagnostics-transfer`, `wide-demo3-fallback` → `diagnostics-fallback` (`.png`, в `assets/screenshots/`).
Кнопку «Выберите файл» рисует сам браузер: в headless shell она всегда английская. Для русского снимка
на macOS укажите в `DEMO_CHROME` скрипт, который запускает полный Chromium с `-AppleLanguages "(ru)"`.

Снимки `wide-*` — ширина 1440 пикселей, `narrow-*` — 390. Скрипт также проверяет отсутствие
горизонтального переполнения и падает при ошибках страницы.

| Сервер | Состояние | Что смотреть |
|---|---|---|
| 1 | Полная изоляция | `*-demo1.png`: кнопки «Синхронизировать» и «Проверить» недоступны, данные с датой получения |
| 2 | Работает только SSH | `*-demo2-map.png`: TCP и баннер успешны, для VPN и передачи «Нет данных» |
| 3 | Передача только в одной сети | `*-demo3-transfer.png`: дома получен весь файл, в мобильной сети обрыв после 16 КиБ; `*-demo3-preview.png` — состав файла до импорта (отправки нет) |
| 4 | Кандидат на резерв | `*-demo3-fallback.png`: у резерва успешные замеры в обеих сетях, рядом предупреждение, что разные провайдеры и ASN не гарантируют независимости |

Сценарий проверяет отображение синтетических ответов, открытие панели отчётов с клавиатуры
и ширину содержимого. Реальную передачу и выход через туннель владелец проверяет отдельно
на одноразовом стенде — см. [Диагностика сбоя](../../docs/owner/diagnostics.md).
