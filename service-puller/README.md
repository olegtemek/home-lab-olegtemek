# Service Puller

Go-сервис обновляет контейнеры в Docker Compose-проекте, в котором он сам запущен. При запуске он определяет имя проекта по метке своего контейнера. `POST /deploy/{service_name}` скачивает образ из `image:` выбранного сервиса и пересоздаёт его контейнеры. Compose ждёт запуска контейнеров и проверяет healthcheck, если он задан. При ошибке скачивания пересоздание пропускается. [Документация Docker Compose](https://docs.docker.com/reference/cli/docker/compose/up/)

## Публикация образа

[Workflow Service Puller](../.github/workflows/service-puller.yml) публикует образы для `linux/amd64` и `linux/arm64` с тегами `latest` и `sha-<короткий SHA>`. Публикация запускается при изменениях в `service-puller` или в файле workflow на ветке `main`. Её также можно запустить вручную на `main`. Workflow использует секреты `DOCKERHUB_USERNAME` и `DOCKERHUB_TOKEN`. Токену нужно право записи в репозиторий `service-puller` на Docker Hub.

## Запуск в домашнем стеке

Выполните из корня репозитория. Если файла `.env` ещё нет, создайте его из шаблона.

```sh
(umask 077 && cp -n .env-example .env)
openssl rand -hex 32
```

Укажите `SERVICE_PULLER_IMAGE=olegtemek/service-puller` в `.env`. Если образ опубликован под другим именем, укажите имя репозитория Docker Hub без тега. Вставьте сгенерированный токен в `SERVICE_PULLER_DEPLOY_TOKEN`. В `SERVICE_PULLER_DEPLOY_SERVICES` укажите имена разрешённых сервисов через запятую. Шаблон разрешает обновлять `all-cash`. У каждого сервиса должен быть `image:`, доступный Docker daemon. Оставьте сам `service-puller` вне этого списка.

```sh
docker compose up -d service-puller
docker run --rm -it --network "container:$(docker compose ps -q service-puller)" \
  curlimages/curl --fail-with-body -X POST --user deploy http://127.0.0.1:8080/deploy/all-cash
```

`curl` запросит пароль. Введите токен из `.env`. При успехе API вернёт `204 No Content`.

## Настройки Compose

При каждом `docker compose up -d service-puller` Compose скачивает `${SERVICE_PULLER_IMAGE}:latest` из Docker Hub. Если запускаете Compose из другого каталога, задайте `SERVICE_PULLER_PROJECT_DIR` абсолютным путём к корню репозитория. Если Docker socket расположен по нестандартному пути, укажите его в `SERVICE_PULLER_DOCKER_SOCKET`.

Внутри контейнера каталог проекта смонтирован по тому же абсолютному пути. Это позволяет Compose передавать Docker daemon корректные пути относительных bind mounts. Если целевой Compose-файл читает файлы вне каталога проекта, смонтируйте их в `service-puller` по тем же абсолютным путям.

Доступ к Docker socket даёт широкие права на Docker daemon. В сети Compose API доступен по адресу `http://service-puller:8080`. Для удалённых запросов используйте HTTPS через доверенный reverse proxy. [Docker socket](https://docs.docker.com/engine/security/protect-access/) · [HTTP Basic Auth](https://www.rfc-editor.org/rfc/rfc7617.html)

## Ответы API

| Код | Значение |
| --- | --- |
| 204 | Сервис обновлён |
| 401 | Неверное имя пользователя или токен |
| 404 | Сервис отсутствует в списке разрешённых |
| 405 | Запрос отправлен методом, отличным от POST |
| 409 | Обновление уже выполняется |
| 502 | Compose вернул ошибку |
| 504 | Обновление превысило лимит в 10 минут |

Подробности ошибок доступны в `docker compose logs service-puller`.
