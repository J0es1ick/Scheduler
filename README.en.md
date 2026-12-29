<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/SchedulerTeam/.github/main/assets/banner-dark-en.svg">
    <img src="https://raw.githubusercontent.com/SchedulerTeam/.github/main/assets/banner-light-en.svg" alt="Scheduler — class schedules for students and teachers" width="100%">
  </picture>
</p>

<p align="center"><a lang="ru" href="README.md">Русский</a> · <strong>English</strong></p>

<p align="center">
  <strong><a href="https://t.me/schedule_free_bot">Open the bot</a></strong> ·
  <a href="https://schedule.jskonst.ru/?lang=en">Website</a> ·
  <a href="docs/guide.md">Guide (RU)</a> ·
  <a href="docs/managed-parsers.md">Add a university (RU)</a> ·
  <a href="https://github.com/SchedulerTeam/.github/blob/main/SUPPORT.en.md">Get help</a>
</p>

<p align="center">
  <a href="https://github.com/SchedulerTeam/Scheduler/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/SchedulerTeam/Scheduler/actions/workflows/ci.yml/badge.svg?branch=master"></a>
  <a href="https://github.com/SchedulerTeam/Scheduler/actions/workflows/codeql.yml"><img alt="CodeQL" src="https://github.com/SchedulerTeam/Scheduler/actions/workflows/codeql.yml/badge.svg?branch=master"></a>
  <a href="https://github.com/SchedulerTeam/Scheduler/actions/workflows/semgrep.yml"><img alt="Semgrep" src="https://github.com/SchedulerTeam/Scheduler/actions/workflows/semgrep.yml/badge.svg?branch=master"></a>
</p>

**Scheduler** brings university timetables to Telegram. See your next class and get notified when the university moves it. If your group agrees to meet in a different room before the official schedule changes, update your own copy in the Mini App.

## Get started in a minute

Use `/language en` for English or `/language ru` for Russian in Telegram and MAX. The **EN / RU** button on the website, in the Mini App and in the admin panel saves your choice in the browser. Scheduler AI understands requests in Russian. Course names and personal notes stay in their original language.

1. Send `/start` to [the bot](https://t.me/schedule_free_bot), choose your role and university. Students select a group. Teachers search by surname and confirm their full name.
2. Send `/today`, `/week` or a group number such as `4/147`. Looking up another group leaves your primary group unchanged. View the schedule as text or an image, or export it as ICS, CSV or JSON.
3. Send `/daily 07:00` for a daily summary at 7 am in your university’s time zone. Use `/reminders 20` to get a reminder 20 minutes before each class.

In **My schedule**, you can cancel a class for yourself, change its room or teacher, add a note or set a reminder. Apply a change to selected dates or the whole series. When the source publishes a new schedule, the Mini App helps you review your changes.

<p align="center">
  <a href="docs/screenshots/schedule.png"><img src="docs/screenshots/schedule.png" width="24%" alt="Student Mini App showing the next class, calendar and personal changes"></a>
  <a href="docs/screenshots/admin.png"><img src="docs/screenshots/admin.png" width="72%" alt="Admin dashboard showing import statistics and source health"></a>
  <br>
  <sub>Personal schedule and admin dashboard with demo data. Click either screenshot to enlarge it.</sub>
</p>

**Scheduler AI** answers questions about classes in Russian. Try “Сколько пар завтра у 4/147?” (“How many classes does 4/147 have tomorrow?”), then “А в пятницу?” (“What about Friday?”). The model identifies the intent and parameters. Scheduler uses timetable data to build the answer. Availability depends on service settings.

## Universities and sources

| University | Official schedule | Integration |
| --- | --- | --- |
| ISUCT | [Ivanovo State University of Chemistry and Technology](https://www.isuct.ru/student/schedule) | [ISUCT adapter](internal/infrastructure/scraper/isuct) |
| ISPU | [Ivanovo State Power University](http://schedule.ispu.ru/) | [ISPU adapter](internal/infrastructure/scraper/ispu) |
| IVGPU | [Ivanovo State Polytechnic University](https://ivgpu.ru/raspisanie) | [Managed parser](integrations/ivgpu) |

Check source status with `/sources`. To flag an error, open the relevant day and use `/report`. To add a university, [suggest a source](https://github.com/SchedulerTeam/Scheduler/issues/new?template=university-en.yml) or send the link via `/hotline`.

## How Scheduler works

Parsers and connectors submit a timetable snapshot. Scheduler compares it with the previous publication, flags suspicious changes for review and queues notifications in PostgreSQL after publication. Personal changes apply only when Scheduler prepares that user’s schedule.

| Component | Where to look |
| --- | --- |
| [Architecture and module boundaries](docs/architecture.md) | [Domain](internal/domain) · [Use cases](internal/application) · [Adapters](internal/adapters) · [Infrastructure](internal/infrastructure) |
| Messaging | [Telegram](internal/adapters/telegram) · [MAX](internal/adapters/maxbot) · [Mini App entry](internal/adapters/miniapp) |
| Personal schedule, admin panel and website | [React and TypeScript](web/admin/src) · [Personal workspace](web/admin/src/pages/personal) · [Website](web/site/src) |
| Scheduler AI | [Python model and training](ai) · [Dialogue context](internal/application/dialogue) · [Actions](internal/adapters/assistant) · [Configuration](docs/operations.md#scheduler-ai) |
| Data and operations | [Migrations](migration) · [Operations and backups](docs/operations.md) · [Release checklist](docs/release-checklist.md) |

For a new source, start with the [parser guide](docs/managed-parsers.md) and [Parser SDK](parser/v1). You can also send JSON over HTTPS or integrate the [connector API](docs/connector-api.md) with the [Go SDK](connector/v1) or [Python SDK](sdk/python). See the [JSON Schema](docs/schema/schedule-snapshot-v1.json) and [OpenAPI definition](docs/openapi/connector-v1.yaml). The detailed developer guides are in Russian.

## Development

Use Node.js 22 and demo data to preview the interfaces. Run each interface from the repository root in a separate terminal.

| Interface | Install | Demo |
| --- | --- | --- |
| Admin panel and Mini App | `npm ci --prefix web/admin` | `npm run demo --prefix web/admin` |
| Website | `npm ci --prefix web/site` | `npm run demo --prefix web/site` |

Open the [admin panel](http://127.0.0.1:15183/), [personal schedule](http://127.0.0.1:15183/app?section=schedule) or [website](http://127.0.0.1:15184/). The demos run without a bot token or access to the production database.

[Build and test (RU)](docs/guide.md#проверка) · [Contributing](https://github.com/SchedulerTeam/.github/blob/main/CONTRIBUTING.en.md) · [Open an issue](https://github.com/SchedulerTeam/Scheduler/issues/new/choose) · [Report a vulnerability privately](https://github.com/SchedulerTeam/Scheduler/security/advisories/new)

## License

The source is available for review. You may modify, build and run it locally to investigate defects and prepare contributions to the official project. Independent deployments, including personal and free instances, are prohibited. See the [Scheduler Source Review and Contribution License](LICENSE) for the full terms.

Created by [Yury Kremnev](https://github.com/J0es1ick).
