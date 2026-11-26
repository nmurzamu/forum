Инструкция по запуску проекта (Docker / Local)
1. Запуск через Docker (Рекомендуемый способ)
Этот метод работает одинаково на Ubuntu и Windows (при наличии Docker Desktop). Он автоматически настроит окружение и скомпилирует проект.

Сборка образа: Откройте терминал в папке проекта и выполните:

Bash

docker build -t myforum .
Запуск контейнера: Мы монтируем файл базы данных, чтобы ваши форумы и пользователи не удалились после остановки контейнера.

Для Ubuntu:

Bash

docker run -d -p 6767:6767 -v $(pwd)/forum.db:/root/forum.db --name forum-app myforum
Для Windows (PowerShell):

PowerShell

docker run -d -p 6767:6767 -v ${PWD}/forum.db:/root/forum.db --name forum-app myforum
2. Запуск напрямую (Без Docker)
Для Ubuntu / Linux:
Убедитесь, что установлен Go: go version.

Установите библиотеку для работы с SQLite:

Bash

sudo apt update && sudo apt install build-essential sqlite3
Загрузите зависимости и запустите:

Bash

go mod tidy
go run .
Для Windows:
Установите Go с официального сайта.

Для работы SQLite в Windows вам может понадобиться компилятор gcc (например, через MinGW-w64).

В PowerShell выполните:

PowerShell

go mod tidy
go run .
3. Доступ к приложению
После запуска (любым из способов) откройте браузер и перейдите по адресу: 👉 http://localhost:6767

🛠 Полезные команды Docker
Остановить проект: docker stop forum-app

Удалить контейнер: docker rm forum-app

Посмотреть логи (если что-то не работает): docker logs forum-app