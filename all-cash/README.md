# All Cash

В `server/` находится Go API, в `pwa-mobile-client/` — веб-клиент. `Dockerfile` собирает их в один образ. Для локального запуска из этой папки скопируйте `.env.example` в `.env` и выполните `docker compose up -d --build`. Веб-клиент доступен на `http://127.0.0.1:8081`, API — на `http://127.0.0.1:8000`.

## Публикация и деплой

[GitHub Actions](../.github/workflows/all-cash.yml) запускается при изменении `all-cash/` или самого workflow в `main`. Его также можно запустить вручную из `main`. После тестов сервера workflow публикует `<пользователь>/all-cash` в Docker Hub с тегами `latest` и `sha-<короткий SHA>` для `linux/amd64` и `linux/arm64`.

Добавьте четыре секрета в `Settings → Secrets and variables → Actions` репозитория home-lab. [Документация GitHub](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/use-secrets#creating-secrets-for-a-repository)

| Секрет | Значение |
| --- | --- |
| `DOCKERHUB_USERNAME` | Владелец репозитория `all-cash` на Docker Hub |
| `DOCKERHUB_TOKEN` | Токен Docker Hub с правом публикации в `all-cash` |
| `SERVICE_PULLER_URL` | Базовый HTTPS-адрес Service Puller, доступный раннеру GitHub Actions, например `https://deploy.example.com` |
| `SERVICE_PULLER_DEPLOY_TOKEN` | Значение `SERVICE_PULLER_DEPLOY_TOKEN` из `.env` домашнего стека |

В `.env` домашнего стека укажите `ALL_CASH_IMAGE=<пользователь>/all-cash` и включите `all-cash` в `SERVICE_PULLER_DEPLOY_SERVICES`. Прокси или туннель по адресу из `SERVICE_PULLER_URL` должен направлять `POST /deploy/all-cash` на `http://service-puller:8080` с заголовком `Authorization`. Запрос ждёт завершения обновления, которое может занять до 10 минут.

После публикации workflow отправляет `POST /deploy/all-cash` с Basic Auth. Service Puller скачивает `latest` и пересоздаёт `all-cash` из [корневого Compose](../docker-compose.yml). Workflow ждёт `204`, который Service Puller возвращает после проверки готовности API и веб-клиента. [Настройки Service Puller](../service-puller/README.md)
