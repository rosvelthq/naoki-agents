---
key: recipe/php-laravel-ubuntu
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [php, laravel, composer, sqlite, node, vite]
evidence: [matrix-laravel]
---
# Laravel: PHP version must satisfy composer.lock, composer + node in the image, artisan serve --host

Applies with composer.json + artisan. Check `require.php` in composer.json AND the locked packages: a first attempt with php8.3 failed in SETUP with "symfony/console v8.x requires php >=8.4.1 -> your php version (8.3.6) does not satisfy" (Ubuntu 24.04's apt ships 8.3). Fix: add the ondrej PPA and install the needed minor.

Working IMAGE.BUILD (ubuntu:24.04):
```
- RUN: "apt-get update && apt-get install -y --no-install-recommends software-properties-common ca-certificates curl git unzip zip && add-apt-repository -y ppa:ondrej/php && apt-get update && apt-get install -y --no-install-recommends php8.4-cli php8.4-common php8.4-sqlite3 php8.4-curl php8.4-mbstring php8.4-xml php8.4-zip php8.4-bcmath php8.4-intl php8.4-readline && rm -rf /var/lib/apt/lists/*"
- RUN: "curl -sS https://getcomposer.org/installer | php -- --install-dir=/usr/local/bin --filename=composer"
- RUN: "curl -fsSL https://deb.nodesource.com/setup_22.x | bash - && apt-get install -y nodejs && rm -rf /var/lib/apt/lists/*"
```
Node is needed when the setup script runs npm install/build (Vite assets). Set `COMPOSER_ALLOW_SUPERUSER: "1"` (builds run as root).
SETUP: `touch database/database.sqlite` then `composer run setup` (Laravel's own script: install, key:generate, migrate, npm build). RUN: `php artisan serve --host 0.0.0.0 --port "${PORT:-8000}"`; artisan serve defaults to 127.0.0.1:8000, so the flags are required.
Verify: `php -v`, `composer -V`, `php -m | grep -i sqlite` in VERIFY.
