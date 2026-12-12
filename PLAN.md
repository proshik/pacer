# Implementation Plan

## Summary
- Состояние на 2026-11-04: этапы 1–2 завершены; последняя продуктовая задача этапа 3 —
  inline и подготовленные сообщения Mini App — реализована и проверена локально. Этап 4 не начат.
- Интерфейс: Vanilla JS/CSS; существующий дизайн и браузерное копирование ссылки сохраняются.
- Публикация: ручной release workflow, образы в GHCR для amd64/arm64; wasm закоммичен.
- Развёртывание: образ собирает только серверный бинарь и встраивает закоммиченные
  wasm-артефакты; история расчётов в томе `/data`.
- Проверки: race, vet, golangci-lint 2.13 через go run, TinyGo build.sh, go build, browser all
  и `docker build .`.
- Живую проверку Telegram и настройку BotFather выполняет владелец; локально — без секретов.

## Контракт inline и «Поделиться» (2026-11-04)
- [x] InlineQuery проходит существующий plan.Parse (Auto). Валидный свободный план даёт один
  article: локализованная фраза дистанция/время/темп и обычная HTTPS-ссылка «Открыть в Pacer».
  Пустой, неверный, выходящий за 1000 км/1000 ч запрос и непустой offset дают пустой список.
  Ответ персональный (язык отправителя), кэш 1 с; без HTTPS HOST результатов нет.
- [x] POST /api/v1/share: Authorization: tma <initData>, проверка подписи и возраста 24 ч;
  JSON {distance, time_seconds, language}, границы 1–1000000 м, 1–3600000 с, язык ru/en.
  user_id берётся только из проверенного initData. Сервер строит тот же article из чисел и HOST,
  вызывает savePreparedInlineMessage для личных чатов, групп и каналов (не ботов), возвращает
  {id, expiration_date} с private, no-store. Ошибки: 401 auth, 400 ввод, 503 конфигурация,
  502 Telegram; вызов ограничен 10 с и контекстом запроса. База истории не нужна.
- [x] Существующая кнопка в Mini App с SDK >=8.0 — «Поделиться»: снимок shownPlan и языка
  при клике → POST → shareMessage(id). Повторный клик заблокирован до callback; успех,
  отмена/отказ (callback false: «План не отправлен») и ошибка отражаются в существующем shareNote.
  Ответ 503 (шаринг не настроен) возвращает кнопку к копированию до перезагрузки: тот же клик
  копирует ссылку на снимок, следующие копируют без запроса. Прочие ошибки показывают
  «Не удалось поделиться» и ничего не отправляют и не копируют сами.
  В браузере, старом клиенте или без SDK — прежнее копирование ссылки на shownPlan.
  Ссылки строятся только из d/t/l, никогда из initData, хэша или произвольных URL-параметров.
- Дизайн: существующие CSS-токены (светлый #F3F4F1, тёмный #171C1A, жёлтый акцент),
  шрифт и footer с текущими кнопками/role=status; сетка, размеры и темы не меняются.
- Источники: https://core.telegram.org/bots/api#answerinlinequery,
  https://core.telegram.org/bots/api#savepreparedinlinemessage,
  https://core.telegram.org/bots/webapps (shareMessage, Bot API 8.0+).

## Work Items

### 1) Runtime and Build Upgrade
- [x] Upgrade Go version in `go.mod` and Docker base image.
- [x] Make WASM build reproducible (`wasm_exec.js` + `json.wasm` generation via `build.sh`).
- [x] Keep startup/config behavior explicit and documented.
- [x] Ensure README contains canonical `build`, `test`, and `run` commands.

### 2) UI Refresh (No Breaking Integration)
- [x] Improve visual hierarchy, spacing, contrast, and interactive states.
- [x] Make calculator layout fully responsive.
- [x] Add user-facing validation/error feedback for invalid or empty input.
- [x] Keep existing WASM integration contract (`calcPace`, `calcTime`) unchanged.

### 3) Reliability and Operations Additions
- [x] Add CI checks for test/vet/build/wasm/docker.
- [x] Add health endpoint (`GET /healthz`) for liveness checks.
- [x] Standardize API error responses in debug endpoints.
- [x] Reduce fragile error handling in HTTP + JS↔WASM boundary.

### 4) IDE and Build Target Compatibility
- [x] Add explicit build constraints for `cmd/wasm` (`js/wasm`) to avoid host-OS IDE false errors on `syscall/js`.
- [x] Add non-WASM fallback entrypoint in `cmd/wasm` to avoid IDE/run-config failure: `build constraints exclude all Go files`.

### 5) Local Development Environment Loading
- [x] Load runtime config from environment variables, with optional `.env` fallback when file exists.
- [x] Keep environment variables priority over `.env` values for safe overrides in CI/prod.
- [x] Add unit tests for `.env` loader behavior (missing file, value load, env override precedence).

### 6) Documentation Clarity for Run Modes
- [x] Rewrite `README.md` in Russian with explicit local vs production flow.
- [x] Document separate backend startup and WASM build pipeline.
- [x] Add practical IDE-first startup guide using `.env`.

### 7) Production Container Hardening
- [x] Rewrite Dockerfile to multi-stage build with WASM compilation inside image build.
- [x] Remove misleading runtime config via Docker build args and rely on runtime env only.
- [x] Add `.dockerignore` to prevent secrets/dev artifacts from entering image context.

### 8) UI Layout and Input Ergonomics
- [x] Center app card on desktop viewport and keep mobile-friendly layout behavior.
- [x] Size numeric inputs according to realistic max digit lengths (hours/pace up to 3 digits).
- [x] Add bright-blue active state for fixed distance preset buttons, synchronized with slider/manual distance input.

### 9) Logging Modernization
- [x] Replace ad-hoc `log` usage with structured `log/slog` logging and leveled output.
- [x] Remove `panic`/`Fatal` from library packages (`pkg/...`) and return errors to `main`.
- [x] Add optional `LOG_LEVEL` env override with sane fallback to `DEBUG` behavior.

### 10) Graceful Shutdown
- [x] Add OS signal handling (`SIGINT`/`SIGTERM`) in `main` and stop server via `http.Server.Shutdown`.
- [x] Add managed Telegram service lifecycle with `Close(ctx)` to stop polling and worker goroutines.
- [x] Ensure coordinated shutdown sequence logs completion and error states.

### 11) GitHub Workflows Refresh
- [x] Consolidate CI and Docker workflows into one maintained workflow file.
- [x] Update action versions to current majors and remove deprecated workflow patterns.
- [x] Align triggers with active branches (`master` + `main`) and tagged release publishing (`v*`).

## Roadmap 2026-09 (по итогам ревизии репозитория)

Источник: аудит репозитория, разбор конкурентов и анализ WASM-стека.
Монетизация из плана исключена по решению владельца проекта.

### 12) Этап 1. Гигиена
- [x] Разделить сломанный `<meta charset ... name="viewport">` в `assets/index.html` на два тега.
- [x] Свести интерфейс к одному языку и выставить корректный `<html lang>`.
- [x] Убрать Bootstrap 4, jQuery и ion-rangeslider; перейти на нативный `input[type=range]` и CSS Grid.
- [x] Починить сообщение об ошибке в `handleTimeCmd` (печатает `arguments[1]` вместо `arguments[0]`).
- [x] Починить недостижимую ветку `"field is required"` в `pkg/http/rest/handler.go`.
- [x] Убрать бессмысленный `% 60` для часов в `cmd/wasm/main.go`.
- [x] Отвечать на неизвестные команды подсказкой вместо молчаливого приветствия.
- [x] Добавить `go test -race` и golangci-lint в CI.
- [x] Добавить файл лицензии.
- [x] Добавить Dependabot для Go-модулей и GitHub Actions.

### 13) Этап 2. Фундамент
- [x] Перевести сборку WASM на TinyGo: браузерный бандл — на TinyGo (0,93 МБ вместо 4,54 МБ, ответы побайтно совпадают), серверный reactor с `go:wasmexport` остаётся на обычном Go.
- [x] Исполнять тот же артефакт на сервере через wazero.
- [x] Мигрировать с `go-telegram-bot-api v4` на `go-telegram/bot` (Bot API 10.3).
- [x] Заменить `NYTimes/gziphandler` на `klauspost/compress/gzhttp`.
- [x] Вынести `/api/v1` из-под флага `DEBUG`.
- [x] Добавить состояние расчёта в URL (shareable-ссылка).
- [x] Покрыть тестами `pkg/telegram` (сейчас 0%).

### 14) Этап 3. Продукт
- [x] Telegram Mini App: проверка `initData` на сервере (`pkg/miniapp`, `/api/v1/me`) и интеграция на странице — тема, вход, SDK только внутри Telegram.
- [x] Проверить живой запуск Mini App (через `setChatMenuButton`, без BotFather); вход с полем `signature` прошёл — оно участвует в проверке `hash`.
- [x] Таблица сплитов.
- [x] Предсказание времени по формулам Ригеля и Кэмерона.
- [x] VDOT и тренировочные зоны по Дэниелсу.
- [x] Карточка результата картинкой в чат: `pkg/card` (шрифты Go, кириллица без своего TTF), `GET /api/v1/card.png` и команда бота `/card`.
- [x] SQLite и история расчётов на сервере: `pkg/history`, `/api/v1/runs` (список, сохранение, удаление), `DB_PATH`, том `/data` в образе.
- [x] Сохранённые расчёты на странице Mini App: кнопка «Сохранить», список «новые сверху» с темпом и датой, возврат расчёта в калькулятор, удаление.
- [x] Сохранённые расчёты в обычном браузере: `localStorage`, не больше 50, как на сервере; в Mini App без серверной истории — тоже в браузере.
- [x] Меню команд бота в Telegram на двух языках.
- [x] Бот как вход в приложение: планы текстом без команды (`pkg/plan`), ответы с кнопками «Раскладка», «Прогноз», «Карточка», «Открыть в Pacer», кнопка «Открыть Pacer» в `/start`, ссылки `startapp` на странице.
- [x] Инлайн-режим (`@PacerGoBot марафон 3:30` в любом чате) и `savePreparedInlineMessage` для кнопки «Поделиться» в Mini App.
- [x] Метрики Prometheus для коллектора Krill: `pkg/metrics`, отдельный листенер `METRICS_ADDR`, Bearer-токен `KRILL_METRICS_TOKEN`; HTTP по шаблону маршрута (вебхук — `/{telegram_token}`), апдейты, ошибки отправки и сбросы очередей бота, операции истории.
- [x] Метрика состояния вебхука (`getWebhookInfo` раз в 5 мин: наш ли, `pending_update_count`, время последней ошибки доставки, проверки по результату, режим бота) и общий счётчик ошибок `pacer_errors_total{component}` для алертов Grafana; вебхук не снимается при остановке.
- [x] Бот в стиле страницы, без эмодзи: приветствие в HTML с примерами в `<code>` и именем отправителя, фото приветствия (`card.Greeting`, `file_id` на язык, запасной путь текстом), `setMyDescription`/`setMyShortDescription` на двух языках, аватар и картинка описания для BotFather (`cmd/botfather`, `docs/botfather/`).
- [ ] Владельцу: загрузить `docs/botfather/avatar.png` (`/setuserpic`) и `description.png` (`/setdescriptionpic`) в @BotFather и проверить приветствие на живом клиенте.

### 14.1) Этап 3. UI и UX
Цель: интерфейс, который выглядит спроектированным под беговой калькулятор, а не собранным из шаблона, и на телефоне в Telegram удобнее конкурентов.

Процесс
- [x] Перед любой правкой UI загружать скилл `frontend-design`; сначала дизайн-план (палитра, типографика, сетка), потом код.
- [x] Избегать шаблонной «AI-эстетики»: градиентные hero-блоки, Inter/Space Grotesk по умолчанию, эмодзи вместо маркеров, карточки внутри карточек, одинаковые скругления и тени на всём подряд.
- [x] Перед коммитом UI — проверка в браузере: обе темы, ширина 400 px, консоль без ошибок.
- [x] Ограничение: `calcTime()` читает и пишет поля по id — при редизайне либо сохранить id, либо сначала поменять контракт JS↔WASM.

Иерархия и компоновка
- [x] Результат — главный элемент экрана: крупные цифры с `tabular-nums`, поля ввода вторичны.
- [x] Mobile-first: основной сценарий — Telegram на телефоне; тач-цели не меньше 44 px.
- [x] Показать на странице таблицу сплитов, прогноз по Ригелю и Кэмерону, VDOT и тренировочные зоны (данные из `/api/v1/splits`, `/api/v1/predict`, `/api/v1/vdot`).

Ввод и состояния
- [x] Состояние загрузки WASM (сейчас 3 МБ) вместо молча заблокированных полей.
- [x] Нелинейный слайдер дистанции: две трети дорожки — до 50 км с шагом 100 м, дальше до 500 км с шагом 1 км, риска на изломе.
- [ ] Оценить ввод времени одной строкой (`3:10:49`) вместо трёх спиннеров. Пока оставлены сегменты-колёсики: они дают ввод без клавиатуры на телефоне.
- [x] Понятные ошибки валидации рядом с полем, а не одной строкой внизу.

Темы, доступность, окружение
- [x] Тёмная тема по `prefers-color-scheme` в вебе.
- [x] `themeParams` Telegram: из хэша сразу, затем из SDK и по событию `themeChanged`.
- [x] Доступность: `aria-live` на результате, управление спиннерами с клавиатуры, видимый фокус.
- [x] PWA: манифест, иконки и service worker для офлайна на старте забега (сначала сеть, без сети — кэш).
- [x] Превью ссылки: сервер пишет в `og:`-теги план из самой ссылки («Марафон за 3:44:20 — это 5:19 на километр») на языке того, кто делится.
- [x] Локализация: страница и бот на русском и английском; язык — выбор вручную, затем `language_code` из Telegram, затем язык браузера.

### 15) Этап 4. Фронтир
- [ ] Описать контракт JS<->WASM в `.wit`.
- [ ] Вынести сплиты, прогноз и VDOT в контракт wasm-модуля: сейчас `/api/v1/splits`, `/api/v1/predict` и `/api/v1/vdot` считают нативно, и `CALC_ENGINE` на них не действует.
- [ ] Собрать компонент `wasip2` и сгенерировать браузерную сторону через `jco transpile`.
- [ ] Разбор GPX/FIT в браузере с поправкой на рельеф.

<<<<<<< HEAD
### 16) Редизайн страницы (Hallmark, тема Sport)
- [x] Новая система по согласованному макету: прохладная бумага, сине-чёрный текст, узкие прописные заголовки, жёлтый `#FFD21F` только заливкой.
- [x] Одна тёмная полоса-табло со своими токенами `--strip-*`: дистанция, время и темп, кнопки и раскладка сеткой (4 колонки, на телефоне 2), риска на 5-м км, финиш жёлтым.
- [x] Свои шрифты в `assets/fonts/` (woff2, latin + cyrillic, OFL рядом), офлайн через `SHELL`, строки в `assets_test.go`; `font/woff2` отдаётся и в Alpine.
- [x] Ползунок дистанции — дорога из иконки: асфальт, края 0.3, жёлтая осевая, пройденная часть ярче; шкала и клавиатура прежние.
- [x] Подвал: «© 2020–<текущий год>, proshik» (год ставит скрипт) и знак GitHub со ссылкой на репозиторий (Primer Octicons), строки в обоих словарях.
- [x] Проверка `scripts/checks/design.mjs` (шрифты, отсутствие внешних запросов, дорога по пикселям, подвал, полоса в темах Telegram) и шрифты офлайн в `offline.mjs`.
- [x] Подвал ближе к содержимому: отступы перед ним и под ним сокращены по шкале 4 px.
- [x] Логотип — ссылка на главную; в Mini App с хэшем запуска, ссылки для шаринга без него.
- [x] Переключатель светлой и тёмной темы рядом с RU | EN: выбор в `pacer.theme`, `data-theme` до первой отрисовки, в Mini App скрыт; проверка `theme.mjs`.
- [x] Режим «Авто» у языка (`Авто | RU | EN`, сброс `pacer.lang`, `languagechange`) и у темы (кнопка по кругу «Авто → Светлая → Тёмная»); шапка в одну строку на 320 px.
- [ ] Проверить страницу в Safari и Firefox (псевдоэлементы ползунка) и в живом клиенте Telegram.
=======
### 16) Этап 3. Вход через Telegram для обычного браузера + серверная история без Mini App
- [x] `pkg/telegramauth`: OIDC-клиент `oauth.telegram.org` (authorization code + PKCE, строгие `iss`/`aud`/`exp`/`id`, сессия — HMAC-кука `pacer_session`, HttpOnly SameSite=Lax, `Secure` при `DEBUG=false`, 24 ч; состояние в БД не пишется). Подпись `id_token` не проверяется (TLS до `/token`, как у pochitushki/makeMe) — решение зафиксированное.
- [x] Маршруты `GET /auth/telegram`, `GET /auth/telegram/callback`, `POST /api/v1/auth/logout`; `/api/v1/me` и `/api/v1/runs` принимают и `Authorization: tma`, и куку (тот же Telegram ID — история Mini App и браузера общая). Без `TELEGRAM_CLIENT_ID`/`TELEGRAM_CLIENT_SECRET` вход выключен (`302 ?login=notconfigured`), Mini App не меняется.
- [x] Страница: в обычном браузере подвал с «Войти через Telegram» → `/auth/telegram` → после входа имя + «Выйти», раздел сохранённых расчётов работает от серверной SQLite-истории; `?login=` показывается строкой и убирается из адреса; в Mini App (есть `tgWebAppData`) кнопки нет.
- [x] Krill: том `data:/data` уже есть у `pacer` на ams (ежедневный бэкап в b2); на msk том не включён — деплой-шаг владельца (`service.md` обновлён). Переменные входа — секреты Krill.
- [x] Проверки: `go test -race`, vet, fmt; браузерная проверка `scripts/checks/login.mjs` (9/9). Живой вход против oauth.telegram.org и BotFather Login Widget — UNVERIFIED (кредов нет).
>>>>>>> d1d46a8 (add Telegram login for plain browsers and shared server history)

## Validation
- [x] Run: `go test -race ./ ./pkg/...`
- [x] Run: `go vet ./ ./pkg/...`
- [x] Run: golangci-lint v2.13 (`go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.13.0 run ./...`)
- [x] Run: `./build.sh` (TinyGo для браузера, обычный Go для reactor)
- [x] Run: `go build ./...`
- [x] Headless Chrome: 390 px без горизонтального скролла, обе темы, консоль чистая, Tab только по цифрам.
- [ ] Manually verify distance presets, slider sync, pace/time recalculation, and invalid input handling.

## Status Log
- 2026-12-12 (вечер): `SESSION_TTL` — env для жизни сессии браузера (длительность Go или `30d`), дефолт 30 дней; кривое значение — warning и дефолт. TTL течёт из main в IssueSession (MaxAge куки и exp). Релиз v1.7.3 (run 48969806607), деплой #47 на msk — прод проверен curl-цепочкой (healthz/кнопка/302/анон 401).
- 2026-12-12: Первый живой вход через Telegram на проде — работает (подтверждение в приложении → обмен кода → кука → расчёт в SQLite под Telegram ID). Два бойняка пойманы и закрыты по ходу: (1) Allowed URLs бота требовали точный redirect URI OIDC-флоу, не только origin — «redirect_uri required»; (2) обмен кода у Telegram ходит с Basic-авторизацией, не с секретом в теле (д5b1c49, v1.7.1). Плюс добавлен egress-destination `oauth.telegram.org:443` на релей Krill Link (через UI API CP msk; замер 15 с → 0.3 с подтвердил путь). Остаток: том `data:/data` на msk.
- 2026-12-08: `telegram-login` влит в master (перезбазирован поверх `page-redesign`; логин — служебная строка под строкой шапки: у шапки жёсткие проверки «одна строка до 320 px, центры ±2 px», четвёртый контрол в строку не помещается). Релиз v1.7.0: run 48050673991 — verify 3м12с, docker-build 1м06с, образ `ghcr.io/proshik/pacer:1.7.0` + `latest` в GHCR, тег и черновик релиза созданы. Проверки: go build/vet/lint/test -race, браузерные все 11 сценариев (language 65/65, design 99/99, theme 32/32, login 9/9, offline 12/12 и остальные). Дальше — владелец: BotFather Login Widget на `@PacerGoBot` (креды + Allowed URLs pacer-доменов), Krill msk: том `data:/data` + env-секреты `TELEGRAM_CLIENT_ID`/`TELEGRAM_CLIENT_SECRET` (+ опц. `SESSION_SECRET`), деплой v1.7.0, первый живой вход.
- 2026-12-01: Вход через Telegram для обычного браузера (ветка `telegram-login`): `pkg/telegramauth` (OIDC-клиент `oauth.telegram.org` тем же контрактом, что pochitushki/makeMe, stateless-кука `pacer_session`), маршруты `/auth/telegram*` + `POST /api/v1/auth/logout`, `/api/v1/me` и `/api/v1/runs` принимают и initData, и куку (история Mini App и браузера общая по Telegram ID), кнопка входа на странице вне Telegram, `?login=`-подсказка с очисткой запроса, Krill-том для msk задокументирован в `deploy-pacer-msk-link` (код не трогает Krill). Раскомментированные переменные `TELEGRAM_*`/`SESSION_SECRET` в `.env.example`, README и AGENTS.md. Вход напрямую, без дополнительного сервиса-посредника. `go test -race`, vet, fmt — PASS; `scripts/checks/login.mjs` 9/9. Контракт oauth.telegram.org прод-проверен pochitushki/makeMe (тот же код клиента, включая обязательный claim `id`); не проверен только первый живой вход самого pacer — нужен Login Widget на @PacerGoBot (креды per-bot, чужие отлетят на `aud`) и Allowed URLs pacer-доменов.
- 2026-04-23: Added plan file and started implementation.
- 2026-04-23: Upgraded Go baseline to `1.26` and refreshed Docker/build scripts.
- 2026-04-23: Implemented UI refresh and client-side validation/error states.
- 2026-04-23: Added `/healthz`, standardized debug endpoint errors, and added HTTP handler tests.
- 2026-04-23: Added CI workflow and completed local automated checks.
- 2026-04-23: Added `js/wasm` build tags in `cmd/wasm/main.go` to fix IDE `syscall/js` highlighting on non-WASM targets.
- 2026-04-23: Added `cmd/wasm/main_nowasm.go` fallback for non-WASM runs to prevent `build constraints exclude all Go files`.
- 2026-04-23: Added optional `.env` loading in `main.go` with env-first precedence and tests in `main_test.go`.
- 2026-04-23: Rewrote `README.md` in Russian with clear local/production run and WASM build instructions.
- 2026-04-23: Hardened container build: multi-stage Dockerfile with in-build WASM generation and added `.dockerignore`.
- 2026-04-23: Validated Docker build end-to-end and fixed cross-arch backend build via `TARGETARCH/TARGETOS`.
- 2026-04-23: Updated UI layout centering, numeric input widths, and preset button active highlighting in `assets/index.html`.
- 2026-04-23: Fixed preset highlight stability for formatted slider values and made time/pace inputs compact-width on desktop.
- 2026-04-23: Increased slider max distance from `160934` to `200000` (200 km).
- 2026-04-23: Replaced time/pace numeric fields with spin controls (`+/-`, wheel, pointer drag for mouse/touch) while preserving existing input IDs and WASM contract.
- 2026-04-23: Modernized logging with `slog`, added log levels, and removed panic/fatal from internal packages in favor of error propagation.
- 2026-04-23: Implemented graceful shutdown for HTTP server and Telegram service with signal handling and bounded shutdown timeout.
- 2026-04-23: Fixed webhook URL building for hosts with/without scheme and restored `DEBUG` in `.env.example` for local polling startup.
- 2026-04-23: Refreshed GitHub workflows: merged into single `ci.yml`, updated action versions, and aligned branch/tag triggers.
- 2026-04-23: Boosted distance preset visual feedback by removing Bootstrap `disabled` dimming and strengthening active/pressed highlight styles.
- 2026-09-10: Ревизия репозитория: аудит, разбор конкурентов, план на 4 этапа (монетизация исключена).
- 2026-09-10: Этап 1 — разделён сломанный тег `meta` (charset и viewport были в одном элементе), интерфейс переведён полностью на русский, `lang="ru"`.
- 2026-09-10: Этап 1 — убраны Bootstrap 4, jQuery и ion-rangeslider; слайдер на нативном `input[type=range]`, вёрстка на flex/CSS. Страница больше не обращается к внешним CDN.
- 2026-09-10: Этап 1 — исправлены 4 дефекта: аргумент в ошибке `handleTimeCmd`, недостижимая ветка `field is required`, `%60` на часах в WASM (вынесено в `calculator.Split`), ответ на неизвестные команды.
- 2026-09-10: Этап 1 — добавлены тесты `pkg/telegram` (было 0%), тесты `Split` и HTTP-валидации; в CI добавлены `go test -race` и golangci-lint; добавлены LICENSE (MIT) и Dependabot.
- 2026-09-10: Этап 2 — `NYTimes/gziphandler` заменён на `klauspost/compress/gzhttp` под характеризующими тестами.
- 2026-09-10: Этап 2 — `/time` и `/pace` стали `/api/v1/time` и `/api/v1/pace`, работают в обоих режимах и отвечают JSON.
- 2026-09-10: Этап 2 — `cmd/calcwasm` + `pkg/wasmcalc`: тот же `pkg/calculator` исполняется на сервере через wazero (`CALC_ENGINE=wasm`), эквивалентность нативному движку покрыта тестом.
- 2026-09-10: Этап 2 — миграция с `go-telegram-bot-api v4` на `go-telegram/bot` v1.25 (Bot API 10.3); покрытие `pkg/telegram` 0% -> 65.9%, появился сквозной тест отправки через httptest.
- 2026-09-10: Этап 2 — состояние расчёта попадает в URL (`?d=&t=`) через `replaceState`, ссылка восстанавливает расчёт при открытии; добавлена кнопка копирования.
- 2026-09-10: Этап 3 — в `pkg/calculator` добавлены равномерные сплиты (`EvenSplits`), прогноз по Ригелю и Кэмерону, VDOT по Дэниелсу–Гилберту с обратным расчётом и тренировочными зонами E/M/T/I; всё сверено с опубликованной таблицей VDOT. В API и интерфейс пока не выведено.
- 2026-09-10: Этап 3 — формулы выведены в API: `/api/v1/splits` (не больше 500 отметок), `/api/v1/predict` (Ригель и Кэмерон на 6 дистанций), `/api/v1/vdot` (VDOT, зоны, эквиваленты); длительности отдаются как `{text, seconds}`. Эндпоинты считают нативно, мимо `CALC_ENGINE`. Добавлен раздел плана 14.1 «UI и UX».
- 2026-09-10: Этап 3 — общий слой `pkg/analysis`: API и браузерный WASM отдают одни и те же структуры; в браузер экспортированы `calcSplits` (принимает время забега, чтобы финиш совпадал с показанным временем), `calcPredict`, `calcVDOT`. Установлено: рост `json.wasm` с 3,17 до 4,5 МБ дал тулчейн Go 1.27.1, а не код (тот же исходник из ранней ревизии сегодня собирается в 4,5 МБ; `-s -w` экономит лишь 82 КБ).
- 2026-09-10: Этап 3 — редизайн страницы по скиллу `frontend-design`: палитра шоссейного бега (асфальт, бумага, жёлтая разметка только как метка), системный шрифт (как в Telegram, ноль байт, офлайн), время и темп — главное на экране с пометкой рассчитанного числа; на странице раскладка, прогноз и VDOT из браузерного WASM; тёмная тема, состояние загрузки, управление с клавиатуры. Проверено headless Chrome через DevTools Protocol: 390 px без горизонтального скролла, обе темы, консоль чистая, финиш раскладки совпадает со временем в обе стороны расчёта.
- 2026-09-10: Этап 3 — Mini App: свой валидатор `initData` (`pkg/miniapp`) вместо `bot.ValidateWebappRequest`, эндпоинт `/api/v1/me` с `Authorization: tma <initData>` и сроком 24 ч; страница подключает SDK только внутри Telegram, берёт тему и вход из хэша, не дожидаясь SDK; ссылка для шаринга больше не уносит подписанный `initData`. SDK в headless Chrome не загрузился — его ветку (`ready`, `expand`, `themeChanged`) подтвердит только живой запуск.
- 2026-09-10: Этап 3 — история расчётов на сервере: `pkg/history` на `modernc.org/sqlite` (без CGO, одно соединение — очередь вместо «database is locked», проверено 16 параллельными записями под `-race`), `GET/POST /api/v1/runs` и `DELETE /api/v1/runs/{id}` только с `Authorization: tma`, база по `DB_PATH` (в образе `/data/pacer.db`, том `/data`). На странице ещё не выведено.
- 2026-09-10: Этап 3 — сохранённые расчёты на странице Mini App: «Сохранить» становится главной кнопкой, ссылка — второстепенной; тап по записи возвращает расчёт в калькулятор. Вне Telegram и при 503 (нет `DB_PATH`) раздел скрыт. Проверено в headless Chrome с поддельным API через `Fetch`: тела и заголовки запросов, восстановление расчёта, удаление, 390 px без горизонтального скролла, консоль чистая.
- 2026-09-10: Этап 2 — браузерный бандл собирается TinyGo 0.42: `json.wasm` 928 273 байта вместо 4 536 887 (brotli 257 КБ вместо 917 КБ); ответы `calcPace`, `calcSplits`, `calcPredict`, `calcVDOT` и ошибок совпадают побайтно с обычной сборкой, страница проверена в headless Chrome. `WASM_COMPILER=go` — явный запасной путь; TinyGo добавлен в CI и Docker.
- 2026-09-10: Сборка wasm воспроизводима: reactor собирается с `-trimpath -buildvcs=false` — раньше Go вшивал ревизию git, и `calc.wasm` менялся с каждым коммитом без изменений кода. Две сборки подряд дают побайтно одинаковые файлы.
- 2026-09-10: Правки по отзыву: подчёркивание рассчитанного числа — одной линией; ширину разрядов задают цифры, стрелки вынесены из потока; «/км» на базовой линии; Tab ходит только по цифрам, при фокусе число выделяется; у поля метров нет браузерных стрелок; лента пресетов на телефоне затухает у края, за которым есть ещё кнопки.
- 2026-09-10: Рассчитанное число отмечено подписью и чуть более мягким цветом цифр (`color-mix` 85/15) вместо жёлтого подчёркивания — оно дублировало подпись и читалось как ссылка.
- 2026-09-10: Шапка — «план забега» словами («Марафон за 3:44:20 — это 5:19 на километр»), следует за каждым изменением; выбрана из трёх вариантов (нагрудный номер, дорожная разметка). До готовности WASM показывает только «дистанция за время», чтобы при открытии ссылки не мелькал чужой план.
- 2026-09-11: Документация приведена к текущему состоянию: README (возможности, устройство проекта, бот, Mini App, запуск только страницы, CI), AGENTS.md (все пакеты, команды, проверки), сводка и ворота качества в PLAN.md.
- 2026-09-11: Локализация на русский и английский. Страница: словарь `messages` с одинаковыми ключами, разметка помечена `data-i18n`/`data-i18n-label`, числа и даты по локали; переключатель в шапке называет другой язык на нём самом и запоминается в `localStorage`; порядок выбора — ручной выбор, `language_code` из `tgWebAppData`, `navigator.languages`, иначе английский; технические ошибки WASM больше не показываются пользователю. Бот: ответы по `language_code` отправителя (`pkg/telegram/messages.go`), покрытие `pkg/telegram` 65.9% -> 73.5%. Проверено в headless Chrome (36 проверок): в английском режиме нет кириллицы ни в тексте, ни в `aria-label`; смена языка на лету переводит ошибку, шапку, раскладку и сохранённые расчёты; выбор переживает перезагрузку и важнее Telegram; 390 px без горизонтального скролла, консоль чистая.
- 2026-09-11: Docker-образ не собирался: `tinygo/tinygo:0.42.0` работает не под root, и стадия wasm падала на `mkdir /out: Permission denied`. CI этого не ловил — он не запускается для веток. Стадия переключена на `USER root`; образ собран локально (39,2 МБ), бинарь стартует.
- 2026-09-11: PWA: `manifest.json`, иконка «осевая разметка» (`icon.svg` и PNG 192/512/180), статичные `og:`-теги, service worker `sw.js` — сначала сеть, без сети кэш; кэшируются только страница и её файлы. `assets_test.go` отдаёт через настоящий обработчик всё, на что ссылается страница, и проверяет `Content-Type`. Проверено в headless Chrome (11 проверок): манифест без ошибок и устанавливаемый, иконки грузятся, worker активен и управляет страницей; с остановленным сервером ссылка с другим расчётом открывается из кэша и считает (марафон за 3:44:20 — 5:19), консоль чистая.
- 2026-09-11: `json.wasm` из Docker (TinyGo поверх Go образа) на 5,6 КБ больше закоммиченного (TinyGo поверх локального Go 1.26.4); `wasm_exec.js` совпадает побайтно. Обе проверки страницы на докерном `json.wasm` проходят (36/36 и 11/11) — поведение то же, отличаются байты.
- 2026-09-11: Превью ссылки с планом: `GET /` отдаёт `index.html`, где блок между `<!-- og:start -->` и `<!-- og:end -->` заменён тегами с планом из `?d=&t=` (формулировка как в шапке, темп считает тот же движок), абсолютными `og:url` и `og:image` от `HOST` и `og:locale`. Язык превью — `l` из скопированной ссылки (страница получателя его не читает), затем `Accept-Language`, иначе русский. Теги собираются только из разобранных чисел; неполный или неверный план оставляет «Pacer»; страница без маркеров отдаётся без изменений. Покрыто тестами `pkg/http/rest/preview_test.go` и тестом на настоящей странице в `assets_test.go`; в headless Chrome — 39 проверок языка, включая `l` в копируемой ссылке.
- 2026-09-11: Ошибки ввода — под своей группой полей (дистанция, время, темп) вместо одной строки внизу, с точным текстом («Минуты — от 0 до 59», «Темп не может быть 0:00»); поля ссылаются на сообщение через `aria-describedby` и получают `aria-invalid`. Нулевое время теперь отклоняется, как и нулевой темп (раньше молча давало темп 0:00). Проверено в headless Chrome (17 проверок): сообщение появляется только у своей группы, отмечается только неверное поле, исправление снимает ошибку, на десктопе сообщение не сдвигает колонку темпа, 390 px без горизонтального скролла.
- 2026-09-12: Сохранённые расчёты в обычном браузере. Два хранилища с общим интерфейсом: сервер — для вошедшего через Mini App, если сервер ведёт историю; иначе `localStorage` (`pacer.runs`, до 50), в том числе в Mini App при 503. Без доступного хранилища раздела нет. Сохраняется показанный план, а не сырые поля: при минутах «75» раньше ушло бы молча пересчитанное 2:15:39. Проверено в headless Chrome (19 проверок): сохранение, порядок, перезагрузка, открытие, удаление, предел 50, запрет хранилища, серверная история без записи в браузер, откат на браузер при 503; проверки языка, офлайна и ошибок проходят (39, 11, 17).
- 2026-09-12: Docker больше не пересобирает wasm: в образ уходят закоммиченные `assets/json.wasm`, `assets/wasm_exec.js` и `pkg/wasmcalc/calc.wasm` — проверено, оба файла байт в байт лежат в бинаре собранного образа. Стадия TinyGo из Dockerfile убрана, в CI после `./build.sh` добавлен `git diff --exit-code` по этим файлам: забытая пересборка теперь валит сборку, а не уезжает в прод.
- 2026-09-16: Релиз v1.0.0: `result-card` слита в `master`, тег и GitHub Release. Сборочная стадия Dockerfile кросс-компилирует (`--platform=$BUILDPLATFORM`), публикация по тегу собирает amd64 и arm64; локально оба образа собраны (22 и 9 с) и стартуют. Перед релизом: `go test -race`, vet, golangci-lint, `go build`, пять браузерных проверок (43, 11, 17, 19, 22), `docker build`; wasm-исходники с прошлой пересборки не менялись. Образ в Docker Hub не опубликован: Actions недоступны из-за биллинга.
- 2026-09-16: Живой запуск Mini App: туннель cloudflared и кнопка меню через `setChatMenuButton` (без BotFather). Вход прошёл, тема Telegram применилась. Страница открылась на английском — причина ждёт повторного входа: сервер теперь пишет в лог `language_code` и наличие поля `signature`.
- 2026-09-16: Слайдер дистанции стал нелинейным: первые две трети дорожки — 0–50 км с шагом 100 м (на телефоне ~210 м на пиксель вместо ~560), остальное — до 500 км с шагом 1 км; левый край — 100 м вместо недопустимого нуля; стрелки шагают на шаг своего участка; диктор слышит километры (`aria-valuetext`); излом отмечен риской «50 км». Своя шкала поверх нативного `range`, без библиотек. Новая проверка `scripts/checks/slider.mjs` — 22 проверки; остальные проходят (43, 11, 17, 19).
- 2026-09-16: Переключатель языка — пара `RU | EN` с `aria-pressed` вместо кнопки с названием другого языка. Заодно найдено, почему в Mini App он стоял ниже слова Pacer: резерв двух строк (`min-height: 2lh`) из исправления «разъезжающейся» страницы цеплял и абзац с логотипом; резерв оставлен подзаголовку и сноскам. Проверка выравнивания теперь меряет сам текст, а не блок — прежняя по блокам ошибку пропустила. Проверки: 43, 11, 17, 19.
- 2026-09-12: Браузерные проверки переехали из временного каталога сессии в репозиторий: `scripts/checks/` — `language.mjs`, `offline.mjs`, `validation.mjs`, `saved-runs.mjs` и общий `all.mjs`. Пути отвязаны от машины (`ASSETS`, `CHROME`, `CHECK_OUT`), скриншоты по умолчанию уходят во временный каталог. Прогон из репозитория даёт тот же счёт: 39, 11, 17 и 19.
- 2026-09-12: Карточка плана картинкой: `pkg/card` рисует PNG 1200×630 — слева дистанция, время и темп, справа раскладка по отсечкам с финишем. Шрифты Go (`golang.org/x/image/font/gofont`) дают кириллицу без своего TTF в репозитории; шаг отсечек подбирается под высоту колонки, отрисовка детерминирована. Два пути наружу: `GET /api/v1/card.png?d=&t=&l=` (те же параметры, что у превью, кэш на сутки) и команда бота `/card`, ради которой отправитель перестал быть привязан к тексту (`outgoing`: `textReply` и `photoReply`); подпись к фото — та же фраза словами. Команда добавлена в приветствие, в список доступных и в меню Telegram. Тесты: пакет (размер, палитра, наличие отсечек, детерминированность, отказ от нерисуемого плана), эндпоинт (PNG, язык, 400 на неверные параметры), бот (фото с подписью через поддельный сервер Telegram). Новые зависимости — `golang.org/x/image` и `golang.org/x/text`.
- 2026-09-12: Бот: английские ответы переписаны (были «empty arguments», «should be 2 arguments: (pace, dist) separated by a space») — теперь называют аргументы словами; тест на число аргументов проверяет смысл, а не строку. Добавлено меню команд `setMyCommands` на двух языках: без языка английское, с `ru` — русское; ошибка публикации только логируется.
- 2026-09-16: Бот стал входом в приложение. `pkg/plan` (свой разбор, выбран вместо библиотеки) читает план в свободной форме — «марафон 3:30», `10k 4:50`, `21,1 км 1:38:48`, мили, метры, старый синтаксис Go; часы или минуты, финиш или темп решает правдоподобие темпа. Сообщение без команды — тоже план. Ответ — HTML с кнопками: «Раскладка» и «Прогноз» переписывают сообщение таблицей (`editMessageText`), «Карточка» присылает фото, «Открыть в Pacer» открывает страницу на плане; `web_app` только в личке, в группах — обычная ссылка. `/start` — примеры и кнопка «Открыть Pacer». Ошибки называют, чего не хватает, и цитируют непонятые слова. Страница читает `tgWebAppStartParam` (`d42195_t12600`), новая проверка `startapp.mjs` — 18. Бот больше не держит `calculator.Engine`: он считает через `pkg/plan` и `pkg/card`, как и раньше карточка. Проверки: `go test -race`, vet, golangci-lint (0), `go build`, `docker build`, браузер 43, 11, 17, 19, 22, 18.
- 2026-09-16: Причина английского языка в живом Mini App найдена: Telegram прислал `language_code=en` — это язык приложения Telegram у пользователя, страница выбрала верно. Вход с `signature=true` прошёл, так что поле действительно участвует в проверке `hash`.
- 2026-09-16: Логотип в шапке: иконка приложения (32 px) и слово Pacer в 24 px вместо 16 px — прежнее терялось рядом с планом. Проверки страницы: 43, 11, 17, 19, 22, 18.
- 2026-09-16: Заголовок плана легче и мельче (600, 20–28 px вместо 700, 26–40 px): рядом с ним терялся логотип.
- 2026-09-22: Репозиторий пересоздан с переписанной историей (все коммиты — noreply-адрес, рабочих адресов нет) и открыт. Ручной релиз от `master`: workflow `release` — выбор patch/minor/major, проверки `ci.yml`, образ под amd64 и arm64, тег и черновик релиза.
- 2026-09-22: Первый запуск CI после открытия репозитория упал на проверке свежести wasm: артефакты собраны 2026-09-10 на Go 1.27.1, а CI брал Go 1.26.0 из `go.mod`; после смены `go 1.26` на `go 1.26.0` и обновления `x/sys` байты разошлись бы и на 1.27.1. В `go.mod` закреплён `toolchain go1.26.4`, TinyGo 0.42 поставлен локально, оба артефакта пересобраны (`json.wasm` 928 → 382 КБ, сборка воспроизводима). Проверки: `go test -race`, vet, сборка, браузер 43, 11, 17, 19, 22, 18.
- 2026-09-22: CI упал ещё раз уже на `json.wasm`: TinyGo 0.42 из Homebrew на macOS и TinyGo 0.42 под Linux дают разные байты при одном Go 1.26.4, а Linux-сборки на arm64 и amd64 совпадают с CI. `build.sh` на macOS теперь собирает бандл в контейнере `golang:<toolchain>` с TinyGo из deb-пакета; закоммичен бандл, побайтно равный CI (384 358 байт).
- 2026-09-22: Образ публикуется в GitHub Container Registry (`ghcr.io/proshik/pacer`) вместо Docker Hub — через `GITHUB_TOKEN`, без секретов; и ручной релиз, и тег, запушенный руками.
- 2026-09-22: Релиз v1.1.1 выпущен workflow `release`: образ `ghcr.io/proshik/pacer:v1.1.1` и `latest` (amd64, arm64), пакет публичный и привязан к репозиторию. Инструкции для агентов собраны в один `AGENTS.md` (русский, бывший `CLAUDE.md` плюс структура, стиль, тесты, коммиты и безопасность из прежнего английского `AGENTS.md`); `CLAUDE.md` только подключает его строкой `@AGENTS.md`. README: образ из ghcr, уточнено, где при сборке нужна эмуляция.

- 2026-11-04: Завершена оставшаяся продуктовая задача этапа 3: inline-запросы свободного плана,
  POST /api/v1/share с проверкой initData и savePreparedInlineMessage, кнопка Mini App shareMessage
  с сохранением браузерного копирования безопасной ссылки на shownPlan. Обновлены Summary,
  README и AGENTS. Race/vet/golangci-lint 2.13/build.sh/go build/browser all — PASS, таймауты
  соблюдены; wasm-артефакты побайтно не изменились. Живая Telegram-проверка — UNVERIFIED:
  секреты и отправки не использовались; владельцу нужны /setinline и проверка в клиенте.
- 2026-11-16: Выпущены v1.1.1 (опубликован черновик релиза) и v1.2.0 (образ в GHCR для
  amd64/arm64, Latest). Кнопка Mini App при 503 от /api/v1/share возвращается к копированию
  ссылки; правки по ревью: проверка формата подготовленного сообщения, лог неудачного
  копирования, Summary плана.
- 2026-11-16: Бот приведён к стилю страницы (ветка `bot-texts-style`): приветствие `/start` —
  фото 1200×630 на бумаге с дорогой иконки и HTML-подписью (заголовок, примеры в `<code>`,
  команды), непонятое сообщение получает ту же подпись текстом; описание и короткое описание
  бота на ru/en ставятся на старте; аватар и картинка описания для BotFather рисуются
  `go run ./cmd/botfather`. Эмодзи нет — это проверяет тест. Race/vet/golangci-lint/go build —
  PASS; живой Telegram — UNVERIFIED, без прод-токена.
- 2026-11-17: Метрики Prometheus (ветка `prometheus-metrics`, `client_golang` одобрен
  владельцем): свой реестр в `pkg/metrics` с коллекторами Go и процесса, листенер на
  `METRICS_ADDR` отдельно от публичного порта, `GET /metrics` только с
  `Authorization: Bearer $KRILL_METRICS_TOKEN` (constant-time, пустой токен — 401). HTTP
  считается по шаблону маршрута, путь вебхука с токеном в метки не попадает — на это есть тест.
  Race/vet/golangci-lint/go build — PASS; живой запуск обработчиков и листенера с `curl` — PASS;
  сбор в Krill — UNVERIFIED до выкладки.
- 2026-11-19: Метрики для продуктовых алертов (ветка `webhook-error-metrics`, спека deploy
  2026-11-18): `Service.WatchWebhook` читает `getWebhookInfo` сразу и раз в
  `TELEGRAM_WEBHOOK_CHECK_INTERVAL` (5m) в режиме вебхука — `pacer_telegram_webhook_ours`,
  `_pending_updates`, `_last_error_timestamp_seconds`, `_checks_total{result}`, плюс
  `pacer_telegram_mode{mode}`; общий `pacer_errors_total{component}` (telegram, queue, history,
  card, calc). Проверено, что вебхук не снимается при остановке (`Close` его не трогает,
  `deleteWebhook` — только на старте в debug); на это добавлен тест. Race/vet/golangci-lint/go
  build — PASS; scrape настоящего листенера с заглушкой Telegram — PASS; живой Telegram и сбор в
  Krill — UNVERIFIED до выкладки.
- 2026-11-19: Редизайн страницы по Hallmark (ветка `page-redesign`, тема Sport, макет согласован
  владельцем): полоса-табло, свои шрифты в `assets/fonts/` (~101 КБ woff2), ползунок-дорога,
  подвал с автором и ссылкой на исходный код. Тексты, id, обработчики и логика JS сохранены;
  sloplint 0 FAIL / 0 REFLEX (было 13 / 16). Race/vet/golangci-lint/go build и все восемь
  проверок страницы — PASS. Safari, Firefox и живой Telegram — UNVERIFIED.
- 2026-11-19: Правки после просмотра страницы владельцем (ветка `page-redesign`): подвал ближе к
  содержимому, логотип ведёт на главную (в Mini App с хэшем запуска), переключатель светлой и
  тёмной темы с запоминанием выбора и применением до первой отрисовки. Проверки страницы — девять
  скриптов, все PASS; Safari, Firefox и живой Telegram — UNVERIFIED.
- 2026-11-19: Режим «Авто» для языка и темы (ветка `page-redesign`, функцию согласовал владелец):
  `Авто | RU | EN` сбрасывает ручной выбор и следит за `languagechange`, кнопка темы ходит по кругу
  «Авто → Светлая → Тёмная» со значком положения. Проверки страницы — все девять PASS; Safari,
  Firefox и живой Telegram — UNVERIFIED.
