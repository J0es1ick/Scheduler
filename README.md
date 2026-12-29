<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/SchedulerTeam/.github/main/assets/banner-dark.svg">
    <img src="https://raw.githubusercontent.com/SchedulerTeam/.github/main/assets/banner-light.svg" alt="Scheduler — расписание для студентов и преподавателей" width="100%">
  </picture>
</p>

<p align="center"><strong>Русский</strong> · <a lang="en" href="README.en.md">English</a></p>

<p align="center">
  <strong><a href="https://t.me/schedule_free_bot">Открыть бота</a></strong> ·
  <a href="https://schedule.jskonst.ru/">Сайт</a> ·
  <a href="docs/guide.md">Руководство</a> ·
  <a href="docs/managed-parsers.md">Подключить вуз</a> ·
  <a href="https://github.com/SchedulerTeam/.github/blob/main/SUPPORT.md">Помощь</a>
</p>

<p align="center">
  <a href="https://github.com/SchedulerTeam/Scheduler/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/SchedulerTeam/Scheduler/actions/workflows/ci.yml/badge.svg?branch=master"></a>
  <a href="https://github.com/SchedulerTeam/Scheduler/actions/workflows/codeql.yml"><img alt="CodeQL" src="https://github.com/SchedulerTeam/Scheduler/actions/workflows/codeql.yml/badge.svg?branch=master"></a>
  <a href="https://github.com/SchedulerTeam/Scheduler/actions/workflows/semgrep.yml"><img alt="Semgrep" src="https://github.com/SchedulerTeam/Scheduler/actions/workflows/semgrep.yml/badge.svg?branch=master"></a>
</p>

**Scheduler** собирает расписания вузов и показывает ближайшие занятия в Telegram. Если пару перенесли, бот сообщит об изменении. Если группа договорилась о новой аудитории раньше, чем вуз обновил расписание, вы можете указать её в миниаппе для себя.

## Начать за минуту

В Telegram и MAX команда `/language` открывает выбор языка. Команды `/language ru` и `/language en` переключают его сразу. На сайте, в миниаппе и админке кнопка **EN / RU** сохраняет выбор в браузере. Scheduler AI понимает запросы на русском. Названия дисциплин и личные заметки сохраняются в исходном виде.

1. Отправьте [боту](https://t.me/schedule_free_bot) `/start`, выберите роль и вуз. Студент указывает группу, преподаватель находит себя по фамилии и подтверждает ФИО.
2. Откройте `/today`, `/week` или отправьте номер группы, например `4/147`. Просмотр другой группы не меняет основную. Расписание можно получить текстом, картинкой или выгрузить в ICS, CSV и JSON.
3. Для утренней сводки отправьте `/daily 07:00`. Бот учитывает часовой пояс вуза. Команда `/reminders 20` включит напоминания за 20 минут до занятий.

В **личном расписании** можно отменить пару для себя, заменить преподавателя или аудиторию, добавить заметку и напоминание. Для повторяющихся занятий выберите конкретные даты или всю серию. После обновления источника миниапп предложит сверить правки с новым расписанием.

<p align="center">
  <a href="docs/screenshots/schedule.png"><img src="docs/screenshots/schedule.png" width="24%" alt="Миниапп студента с ближайшей парой, календарём и личными правками"></a>
  <a href="docs/screenshots/admin.png"><img src="docs/screenshots/admin.png" width="72%" alt="Панель администратора со статистикой импортов и состоянием источников"></a>
  <br>
  <sub>Личное расписание и панель администратора на демонстрационных данных. Нажмите на экран, чтобы рассмотреть его.</sub>
</p>

**Scheduler AI** понимает текстовые запросы о занятиях. Попробуйте «Сколько пар завтра у 4/147?» и следом «А в пятницу?». Собственная модель определяет намерение и параметры запроса, а ответ строится по данным расписания. Доступность помощника зависит от настроек сервиса.

## Вузы и источники

| Вуз | Расписание | Реализация |
| --- | --- | --- |
| ИГХТУ | [Ивановский государственный химико-технологический университет](https://www.isuct.ru/student/schedule) | [Адаптер ИГХТУ](internal/infrastructure/scraper/isuct) |
| ИГЭУ | [Ивановский государственный энергетический университет](http://schedule.ispu.ru/) | [Адаптер ИГЭУ](internal/infrastructure/scraper/ispu) |
| ИВГПУ | [Ивановский государственный политехнический университет](https://ivgpu.ru/raspisanie) | [Управляемый парсер](integrations/ivgpu) |

Текущий статус источников доступен в `/sources`. Если заметили неточность, откройте нужный день и нажмите `/report`. Чтобы добавить вуз, [предложите источник](https://github.com/SchedulerTeam/Scheduler/issues/new?template=university.yml) или пришлите ссылку через `/hotline`.

## Как устроен Scheduler

Парсеры и коннекторы передают снимок расписания. Scheduler сверяет его с предыдущей публикацией, отправляет подозрительные изменения на проверку и после публикации ставит уведомления в очередь PostgreSQL. Личные правки применяются при выдаче конкретному пользователю.

| Компонент | Где смотреть |
| --- | --- |
| [Архитектура и границы модулей](docs/architecture.md) | [Предметная область](internal/domain) · [Сценарии](internal/application) · [Адаптеры](internal/adapters) · [Инфраструктура](internal/infrastructure) |
| Бот и интеграции с мессенджерами | [Telegram](internal/adapters/telegram) · [MAX](internal/adapters/maxbot) · [Вход в миниапп](internal/adapters/miniapp) |
| Личное расписание, админка и сайт | [React и TypeScript](web/admin/src) · [Личный кабинет](web/admin/src/pages/personal) · [Публичный сайт](web/site/src) |
| Scheduler AI | [Модель и обучение на Python](ai) · [Контекст диалога](internal/application/dialogue) · [Выполнение действий](internal/adapters/assistant) · [Настройка](docs/operations.md#scheduler-ai) |
| Данные и эксплуатация | [Миграции](migration) · [Эксплуатация и резервные копии](docs/operations.md) · [Проверка релиза](docs/release-checklist.md) |

Для нового источника начните с [руководства по парсерам](docs/managed-parsers.md) и [Parser SDK](parser/v1). Можно также передать готовый JSON по HTTPS или подключить [внешний API](docs/connector-api.md) через [Go SDK](connector/v1) или [Python SDK](sdk/python). Контракт описан в [JSON Schema](docs/schema/schedule-snapshot-v1.json) и [OpenAPI](docs/openapi/connector-v1.yaml).

## Разработка

Для проверки интерфейсов достаточно Node.js 22 и тестовых данных. Запустите нужный интерфейс из корня проекта в отдельном терминале.

| Интерфейс | Установка | Деморежим |
| --- | --- | --- |
| Админка и миниапп | `npm ci --prefix web/admin` | `npm run demo --prefix web/admin` |
| Сайт | `npm ci --prefix web/site` | `npm run demo --prefix web/site` |

Откройте [админку](http://127.0.0.1:15183/), [личное расписание](http://127.0.0.1:15183/app?section=schedule) или [сайт](http://127.0.0.1:15184/). Доступ к рабочей базе и токен бота для демо не нужны.

[Сборка и тестирование](docs/guide.md#проверка) · [Правила участия](https://github.com/SchedulerTeam/.github/blob/main/CONTRIBUTING.md) · [Создать задачу](https://github.com/SchedulerTeam/Scheduler/issues/new/choose) · [Сообщить об уязвимости приватно](https://github.com/SchedulerTeam/Scheduler/security/advisories/new)

## Лицензия

Исходный код доступен для изучения. Локальные изменения, сборка и запуск разрешены для исследования ошибок и подготовки предложений в официальный проект. Самостоятельная эксплуатация копий, включая личные и бесплатные экземпляры, запрещена. Полные условия приведены в [Scheduler Source Review and Contribution License](LICENSE).

Автор проекта — [Yury Kremnev](https://github.com/J0es1ick).
