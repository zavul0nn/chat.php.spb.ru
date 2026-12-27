#!/usr/bin/env bash
#
# chat.php.spb installer for Debian/Ubuntu VPS.
#
# The installer manages only:
#   - its own Docker image chat.php.spb:installer;
#   - its own container chat.php.spb (label com.chatphpspb.installer=true);
#   - files /etc/chat.php.spb, /var/lib/chat.php.spb and
#     /etc/nginx/sites-available/chat.php.spb created by this installer.
#
# It never removes other Docker containers, images, networks or volumes.
#
set -Eeuo pipefail

export LC_ALL=C.UTF-8

readonly REPO_URL="https://github.com/zavul0nn/chat.php.spb.ru.git"
readonly REPO_BRANCH="main"
readonly CONTAINER_NAME="chat.php.spb"
readonly IMAGE_NAME="chat.php.spb:installer"
SRC_DIR="/opt/chat.php.spb/src"
readonly CONFIG_DIR="/etc/chat.php.spb"
readonly CONFIG_FILE="${CONFIG_DIR}/config.toml"
readonly DATA_DIR="/var/lib/chat.php.spb"
readonly WEBROOT="/var/www/chat.php.spb"
readonly NGINX_SITE="/etc/nginx/sites-available/chat.php.spb"
readonly NGINX_LINK="/etc/nginx/sites-enabled/chat.php.spb"
readonly NGINX_MARKER="# Managed by chat.php.spb installer (install.sh)."
readonly CONTAINER_UID=10001
readonly CERTBOT_IMAGE="certbot/certbot:latest"
readonly CERTBOT_CONFIG_DIR="/etc/letsencrypt"
readonly CERTBOT_WORK_DIR="/var/lib/letsencrypt"
readonly CERTBOT_LOG_DIR="/var/log/letsencrypt"
readonly CERTBOT_SERVICE="chat.php.spb-certbot.service"
readonly CERTBOT_TIMER="chat.php.spb-certbot.timer"

DOMAIN=""
OWNER=""
EMAIL=""
PORT="8080"
NO_FIREWALL=0
INSTALL_DOCKER=0
SCRIPT_DIR=""

if [[ -n "${BASH_SOURCE[0]:-}" && -f "${BASH_SOURCE[0]}" ]]; then
  SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
fi

usage() {
  cat <<'EOF'
Установка chat.php.spb на Debian/Ubuntu VPS:
Docker-контейнер чата + nginx + сертификат Let's Encrypt.

Использование:
  sudo ./install.sh [параметры]

Параметры:
  --domain ДОМЕН     домен чата, например chat.example.com
                     (DNS A/AAAA должен указывать на этот сервер)
  --owner НИК        ник владельца чата (зарегистрируйте его после установки)
  --email EMAIL      e-mail для Let's Encrypt
  --port PORT        локальный порт приложения, 1024–65535 (по умолчанию 8080)
  --no-firewall      не добавлять правила UFW
  -h, --help         показать эту справку

Если параметры не заданы, установщик спросит их интерактивно.

Безопасность:
  - если Docker уже установлен, он не переустанавливается и не настраивается;
  - установщик не удаляет чужие контейнеры, образы, сети и тома Docker;
  - управляется только контейнер chat.php.spb с меткой com.chatphpspb.installer;
  - существующий чужой nginx-конфиг chat.php.spb не перезаписывается.

Пример:
  curl -fsSL https://raw.githubusercontent.com/zavul0nn/chat.php.spb.ru/main/install.sh \
    | sudo bash

  sudo ./install.sh --domain chat.example.com --owner ВашНик --email you@example.com
EOF
}

log() { printf '[+] %s\n' "$*"; }
warn() { printf '[!] %s\n' "$*" >&2; }
die() { printf '\n[ОШИБКА] %s\n' "$*" >&2; exit 1; }

on_error() {
  local line="$1"
  printf '\n[ОШИБКА] Команда завершилась с ошибкой (строка %s).\n' "$line" >&2
}
trap 'on_error "$LINENO"' ERR

command_exists() { command -v "$1" >/dev/null 2>&1; }

parse_args() {
  while (($# > 0)); do
    case "$1" in
      --domain)
        (($# >= 2)) || die "Не указано значение для --domain"
        DOMAIN="$2"
        shift 2
        ;;
      --domain=*)
        DOMAIN="${1#*=}"
        shift
        ;;
      --owner)
        (($# >= 2)) || die "Не указано значение для --owner"
        OWNER="$2"
        shift 2
        ;;
      --owner=*)
        OWNER="${1#*=}"
        shift
        ;;
      --email)
        (($# >= 2)) || die "Не указано значение для --email"
        EMAIL="$2"
        shift 2
        ;;
      --email=*)
        EMAIL="${1#*=}"
        shift
        ;;
      --port)
        (($# >= 2)) || die "Не указано значение для --port"
        PORT="$2"
        shift 2
        ;;
      --port=*)
        PORT="${1#*=}"
        shift
        ;;
      --no-firewall)
        NO_FIREWALL=1
        shift
        ;;
      -h|--help)
        usage
        exit 0
        ;;
      *)
        die "Неизвестный параметр: $1 (см. --help)"
        ;;
    esac
  done
}

check_host() {
  if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
    die "Запустите установщик от root: sudo bash install.sh ..."
  fi
  if [[ "$(uname -s)" != "Linux" ]]; then
    die "Поддерживается только Linux."
  fi
  if [[ ! -d /run/systemd/system ]]; then
    die "Нужен systemd (Debian/Ubuntu VPS)."
  fi
  command_exists apt-get || die "Поддерживаются Debian/Ubuntu (не найден apt-get)."
  command_exists systemctl || die "Не найден systemctl."
}

detect_docker() {
  if command_exists docker; then
    if ! docker info >/dev/null 2>&1; then
      die "Docker уже установлен, но его демон недоступен. Установщик не переустанавливает и не запускает существующий Docker. Запустите его вручную (например: systemctl start docker) и повторите."
    fi
    log "Docker уже установлен — не переустанавливаю и не меняю его настройки."
  else
    if [[ -x /usr/bin/docker || -x /usr/local/bin/docker || -x /snap/bin/docker ||
          -S /var/run/docker.sock || -S /run/docker.sock ]] ||
       systemctl list-unit-files 2>/dev/null | grep -Eq '^(docker|snap\.docker\.dockerd)\.service[[:space:]]'; then
      die "Docker, похоже, уже установлен (найден бинарник, сервис или сокет), но команда docker недоступна в PATH. Я не устанавливаю второй Docker. Проверьте PATH (например, /snap/bin), запустите демон и повторите."
    fi
    INSTALL_DOCKER=1
    log "Docker не найден — будет установлен пакет docker.io."
  fi
}

check_existing_systemd_service() {
  if systemctl is-active --quiet chat.php.spb.service 2>/dev/null; then
    die "Активен systemd-сервис chat.php.spb.service. Это существующий деплой; установщик не будет его трогать. Остановите и отключите сервис, затем повторите установку."
  fi
  if systemctl is-enabled --quiet chat.php.spb.service 2>/dev/null; then
    die "systemd-сервис chat.php.spb.service включён. Установщик не меняет существующий systemd-деплой. Выполните: systemctl disable --now chat.php.spb.service, затем повторите."
  fi
}

prompt_value() {
  local label="$1" varname="$2" value=""
  if [[ -r /dev/tty && -w /dev/tty ]]; then
    printf '%s: ' "$label" >/dev/tty
    IFS= read -r value </dev/tty || value=""
    printf -v "$varname" '%s' "$value"
    return 0
  fi
  return 1
}

prompt_required() {
  local varname="$1" label="$2"
  if [[ -n "${!varname}" ]]; then
    return 0
  fi
  if ! prompt_value "$label" "$varname" || [[ -z "${!varname}" ]]; then
    die "Не задан параметр $varname. Передайте его аргументом (см. --help) или запустите установщик в терминале."
  fi
}

normalize_and_validate() {
  DOMAIN="$(printf '%s' "$DOMAIN" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')"
  OWNER="$(printf '%s' "$OWNER" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')"
  EMAIL="$(printf '%s' "$EMAIL" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')"
  PORT="$(printf '%s' "$PORT" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')"

  DOMAIN="${DOMAIN#http://}"
  DOMAIN="${DOMAIN#https://}"
  DOMAIN="${DOMAIN%%/*}"
  DOMAIN="$(printf '%s' "$DOMAIN" | tr '[:upper:]' '[:lower:]')"

  if [[ ${#DOMAIN} -gt 253 || ! "$DOMAIN" =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$ ]]; then
    die "Некорректный домен: ${DOMAIN:-<пусто>}. Пример: chat.example.com"
  fi
  if [[ ! "$OWNER" =~ ^[[:alnum:]][[:alnum:]_~!@^().-]{1,15}$ ]]; then
    die "Некорректный ник владельца. Нужно 2–16 символов: буквы, цифры и _ ~ ! @ ^ ( ) . -; первый символ — буква или цифра."
  fi
  if [[ ! "$EMAIL" =~ ^[^[:space:]@]+@[^[:space:]@]+\.[^[:space:]@]+$ ]]; then
    die "Некорректный e-mail для Let's Encrypt."
  fi
  if [[ ! "$PORT" =~ ^[0-9]+$ ]] || (( PORT < 1024 || PORT > 65535 )); then
    die "Порт должен быть числом от 1024 до 65535."
  fi
}

check_nginx_conflicts() {
  if [[ -e "$NGINX_SITE" || -L "$NGINX_SITE" ]]; then
    if ! grep -qF "$NGINX_MARKER" "$NGINX_SITE" 2>/dev/null; then
      die "Файл $NGINX_SITE уже существует и не создан этим установщиком. Я не перезаписываю чужой nginx-конфиг. Сохраните/уберите его и повторите."
    fi
  fi
  if [[ -e "$NGINX_LINK" && ! -L "$NGINX_LINK" ]]; then
    die "$NGINX_LINK уже существует и не является символической ссылкой. Я его не трогаю."
  fi
  if [[ -L "$NGINX_LINK" ]]; then
    local target
    target="$(readlink "$NGINX_LINK" || true)"
    if [[ "$target" != "$NGINX_SITE" ]]; then
      die "Симлинк $NGINX_LINK указывает на $target, а не на $NGINX_SITE. Я его не меняю."
    fi
  fi
}

install_packages() {
  local packages=()
  if [[ "$INSTALL_DOCKER" -eq 1 ]]; then
    packages+=(docker.io)
  fi
  command_exists nginx || packages+=(nginx)
  command_exists git || packages+=(git)
  [[ -f /etc/ssl/certs/ca-certificates.crt ]] || packages+=(ca-certificates)

  if ((${#packages[@]} > 0)); then
    log "Устанавливаю недостающие пакеты: ${packages[*]}"
    apt-get update -qq
    DEBIAN_FRONTEND=noninteractive apt-get install -y "${packages[@]}"
  else
    log "Все нужные пакеты уже установлены — apt не трогаю."
  fi

  command_exists nginx || die "nginx не установлен."
  command_exists git || die "git не установлен."

  if [[ "$INSTALL_DOCKER" -eq 1 ]]; then
    log "Включаю и запускаю установленный Docker."
    systemctl enable --now docker >/dev/null 2>&1 || die "Не удалось запустить только что установленный Docker."
  fi
  docker info >/dev/null 2>&1 || die "Docker недоступен после установки."
}

setup_source() {
  if [[ -n "$SCRIPT_DIR" && -f "$SCRIPT_DIR/Dockerfile" && -f "$SCRIPT_DIR/go.mod" ]]; then
    SRC_DIR="$SCRIPT_DIR"
    log "Использую локальные исходники: $SRC_DIR"
    return 0
  fi

  if [[ -d "$SRC_DIR/.git" ]]; then
    log "Обновляю исходники в $SRC_DIR..."
    if ! git -C "$SRC_DIR" pull --ff-only origin "$REPO_BRANCH"; then
      die "Не удалось обновить $SRC_DIR (возможно, там есть локальные изменения). Установщик не сбрасывает и не удаляет файлы."
    fi
  elif [[ -d "$SRC_DIR" ]]; then
    if [[ ! -f "$SRC_DIR/Dockerfile" || ! -f "$SRC_DIR/go.mod" ]]; then
      die "Каталог $SRC_DIR уже существует, но не похож на исходники chat.php.spb. Я его не трогаю."
    fi
    log "Использую существующие исходники: $SRC_DIR"
  else
    log "Клонирую репозиторий $REPO_URL..."
    install -d -m 755 "$(dirname -- "$SRC_DIR")"
    git clone --depth=1 --branch "$REPO_BRANCH" "$REPO_URL" "$SRC_DIR"
  fi

  [[ -f "$SRC_DIR/Dockerfile" && -f "$SRC_DIR/go.mod" ]] || die "Исходники не найдены в $SRC_DIR."
}

check_docker_conflicts() {
  if docker container inspect "$CONTAINER_NAME" >/dev/null 2>&1; then
    local label
    label="$(docker container inspect -f '{{ index .Config.Labels "com.chatphpspb.installer" }}' "$CONTAINER_NAME" 2>/dev/null || true)"
    if [[ "$label" != "true" ]]; then
      die "Контейнер $CONTAINER_NAME уже существует, но не создан этим установщиком. Я не останавливаю и не удаляю его. Уберите или переименуйте его вручную."
    fi
    log "Найден контейнер установщика $CONTAINER_NAME — он будет обновлён."
  fi

  if docker image inspect "$IMAGE_NAME" >/dev/null 2>&1; then
    local label
    label="$(docker image inspect -f '{{ index .Config.Labels "com.chatphpspb.managed" }}' "$IMAGE_NAME" 2>/dev/null || true)"
    if [[ "$label" != "true" ]]; then
      die "Образ $IMAGE_NAME уже существует, но не помечен как образ этого проекта. Я не перезаписываю его."
    fi
  fi
}

build_image() {
  log "Собираю Docker-образ $IMAGE_NAME из $SRC_DIR..."
  if ! docker build -t "$IMAGE_NAME" "$SRC_DIR"; then
    die "Не удалось собрать Docker-образ. Проверьте подключение к интернету и сообщения выше."
  fi
}

stop_old_container() {
  if ! docker container inspect "$CONTAINER_NAME" >/dev/null 2>&1; then
    return 0
  fi
  local label
  label="$(docker container inspect -f '{{ index .Config.Labels "com.chatphpspb.installer" }}' "$CONTAINER_NAME" 2>/dev/null || true)"
  if [[ "$label" != "true" ]]; then
    die "Контейнер $CONTAINER_NAME больше не помечен как контейнер установщика. Я его не трогаю."
  fi
  log "Останавливаю и заменяю только свой контейнер $CONTAINER_NAME..."
  docker stop --time 15 "$CONTAINER_NAME" >/dev/null 2>&1 || true
  if ! docker rm "$CONTAINER_NAME" >/dev/null 2>&1; then
    die "Не удалось удалить свой контейнер $CONTAINER_NAME."
  fi
}

prepare_config_and_data() {
  install -d -m 755 "$CONFIG_DIR" "$WEBROOT"
  install -d -m 750 -o "$CONTAINER_UID" -g "$CONTAINER_UID" "$DATA_DIR"

  local f
  for f in "$DATA_DIR/chat.php.spb.db" "$DATA_DIR/chat.php.spb.db-wal" "$DATA_DIR/chat.php.spb.db-shm"; do
    if [[ -e "$f" ]]; then
      chown "$CONTAINER_UID:$CONTAINER_UID" "$f"
      chmod 640 "$f"
    fi
  done

  local smtp_lines=""
  if [[ -f "$CONFIG_FILE" ]]; then
    smtp_lines="$(grep -E '^[[:space:]]*smtp_(addr|user|password|from)[[:space:]]*=' "$CONFIG_FILE" || true)"
  fi

  local tmp
  tmp="$(mktemp)"
  {
    printf '# Managed by chat.php.spb installer (install.sh).\n'
    printf 'listen = "127.0.0.1:%s"\n' "$PORT"
    printf 'database = "/data/chat.php.spb.db"\n'
    printf 'public_url = "https://%s"\n' "$DOMAIN"
    printf 'cookie_name = "chatphpspb_session"\n'
    printf 'trusted_proxies = ["127.0.0.1/8", "::1/128"]\n'
    printf 'owner_nick = "%s"\n' "$OWNER"
    if [[ -n "$smtp_lines" ]]; then
      printf '\n'
      printf '%s\n' "$smtp_lines"
    fi
  } >"$tmp"

  if [[ -f "$CONFIG_FILE" ]] && ! cmp -s "$CONFIG_FILE" "$tmp"; then
    local backup
    backup="${CONFIG_FILE}.bak.$(date +%Y%m%d-%H%M%S)"
    cp -a "$CONFIG_FILE" "$backup"
    log "Прежний конфиг сохранён: $backup"
  fi
  install -m 600 -o "$CONTAINER_UID" -g "$CONTAINER_UID" "$tmp" "$CONFIG_FILE"
  rm -f "$tmp"
}

port_is_busy() {
  local port="$1"
  if command_exists ss; then
    if ss -ltn "sport = :$port" 2>/dev/null | tail -n +2 | grep -q .; then
      return 0
    fi
    return 1
  fi
  if command_exists netstat; then
    if netstat -ltn 2>/dev/null | awk '{print $4}' | grep -Eq "[:.]$port$"; then
      return 0
    fi
  fi
  return 1
}

detect_timezone() {
  local tz=""
  if command_exists timedatectl; then
    tz="$(timedatectl show -p Timezone --value 2>/dev/null || true)"
  fi
  if [[ -z "$tz" && -r /etc/timezone ]]; then
    tz="$(tr -d '[:space:]' </etc/timezone)"
  fi
  printf '%s' "$tz"
}

run_container() {
  if port_is_busy "$PORT"; then
    die "Порт 127.0.0.1:$PORT уже занят другим процессом. Я не трогаю чужие сервисы. Освободите порт или укажите --port."
  fi

  local tz env_args=()
  tz="$(detect_timezone)"
  if [[ -n "$tz" ]]; then
    env_args+=(--env "TZ=$tz")
  fi

  log "Запускаю контейнер $CONTAINER_NAME на 127.0.0.1:$PORT..."
  if ! docker run -d \
      --name "$CONTAINER_NAME" \
      --restart unless-stopped \
      --network host \
      --label com.chatphpspb.managed=true \
      --label com.chatphpspb.installer=true \
      --health-cmd "wget -qO- http://127.0.0.1:${PORT}/healthz >/dev/null 2>&1 || exit 1" \
      --health-interval 5s \
      --health-timeout 3s \
      --health-start-period 5s \
      --health-retries 5 \
      "${env_args[@]}" \
      -v "${CONFIG_FILE}:${CONFIG_DIR}/config.toml:ro" \
      -v "${DATA_DIR}:/data" \
      "$IMAGE_NAME" \
      -config "${CONFIG_DIR}/config.toml"; then
    die "Не удалось запустить контейнер $CONTAINER_NAME."
  fi

  log "Жду готовности чата..."
  local ready=0
  for _ in $(seq 1 30); do
    if docker exec "$CONTAINER_NAME" wget -qO- "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then
      ready=1
      break
    fi
    if ! docker container inspect -f '{{.State.Running}}' "$CONTAINER_NAME" 2>/dev/null | grep -qx true; then
      break
    fi
    sleep 1
  done
  if [[ "$ready" -ne 1 ]]; then
    warn "Чат не ответил на /healthz. Последние строки лога контейнера:"
    docker logs --tail 80 "$CONTAINER_NAME" 2>&1 || true
    die "Контейнер $CONTAINER_NAME не запустился корректно."
  fi
}

write_nginx_bootstrap() {
  local tmp
  tmp="$(mktemp)"
  cat >"$tmp" <<EOF
${NGINX_MARKER}
server {
    listen 80;
    listen [::]:80;
    server_name ${DOMAIN};

    location ^~ /.well-known/acme-challenge/ {
        root ${WEBROOT};
        default_type "text/plain";
    }

    location / {
        proxy_pass http://127.0.0.1:${PORT};
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
    }
}
EOF
  install -m 644 "$tmp" "$NGINX_SITE"
  rm -f "$tmp"
}

write_nginx_tls() {
  local tmp
  tmp="$(mktemp)"
  cat >"$tmp" <<EOF
${NGINX_MARKER}
server {
    listen 80;
    listen [::]:80;
    server_name ${DOMAIN};

    location ^~ /.well-known/acme-challenge/ {
        root ${WEBROOT};
        default_type "text/plain";
    }

    location / {
        return 301 https://\$host\$request_uri;
    }
}

server {
    listen 443 ssl http2;
    listen [::]:443 ssl http2;
    server_name ${DOMAIN};

    ssl_certificate     /etc/letsencrypt/live/${DOMAIN}/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/${DOMAIN}/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_prefer_server_ciphers off;

    access_log /var/log/nginx/chat.php.spb.access.log;
    error_log  /var/log/nginx/chat.php.spb.error.log;
    client_max_body_size 55m;

    location / {
        proxy_pass http://127.0.0.1:${PORT};
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
    }
}
EOF
  install -m 644 "$tmp" "$NGINX_SITE"
  rm -f "$tmp"
}

nginx_apply() {
  install -d -m 755 /etc/nginx/sites-available /etc/nginx/sites-enabled
  ln -sfn "$NGINX_SITE" "$NGINX_LINK"
  if ! nginx -t; then
    die "Конфигурация nginx не прошла проверку. Запущенный nginx не перезапускался."
  fi
  systemctl enable nginx >/dev/null 2>&1 || true
  if systemctl is-active --quiet nginx; then
    systemctl reload nginx || die "Не удалось перезагрузить nginx."
  else
    systemctl start nginx || die "Не удалось запустить nginx (проверьте, не заняты ли порты 80/443 другим веб-сервером)."
  fi
}

open_firewall() {
  if [[ "$NO_FIREWALL" -eq 1 ]]; then
    log "Правила UFW не меняю (--no-firewall)."
    return 0
  fi
  if command_exists ufw && ufw status 2>/dev/null | grep -q 'Status: active'; then
    ufw allow 80/tcp >/dev/null
    ufw allow 443/tcp >/dev/null
    log "UFW: разрешены порты 80/tcp и 443/tcp."
  fi
}

get_certificate() {
  local cert_dir="${CERTBOT_CONFIG_DIR}/live/${DOMAIN}"
  if [[ -f "$cert_dir/fullchain.pem" && -f "$cert_dir/privkey.pem" ]]; then
    log "Сертификат Let's Encrypt для ${DOMAIN} уже существует — пропускаю получение."
    return 0
  fi

  if command_exists getent && ! getent ahosts "$DOMAIN" >/dev/null 2>&1; then
    warn "Домен $DOMAIN пока не резолвится. Certbot не сможет выпустить сертификат, пока DNS не укажет на сервер."
  fi

  install -d -m 755 "$CERTBOT_CONFIG_DIR" "$CERTBOT_WORK_DIR" "$CERTBOT_LOG_DIR"
  log "Получаю сертификат Let's Encrypt для ${DOMAIN} через ${CERTBOT_IMAGE}..."
  if ! docker run --rm --pull=always --network host \
      --label com.chatphpspb.managed=true \
      --label com.chatphpspb.role=certbot \
      -v "${CERTBOT_CONFIG_DIR}:${CERTBOT_CONFIG_DIR}" \
      -v "${CERTBOT_WORK_DIR}:${CERTBOT_WORK_DIR}" \
      -v "${CERTBOT_LOG_DIR}:${CERTBOT_LOG_DIR}" \
      -v "${WEBROOT}:/var/www/chat.php.spb" \
      "$CERTBOT_IMAGE" \
      certonly --non-interactive --agree-tos --no-eff-email \
      --email "$EMAIL" \
      --cert-name "$DOMAIN" \
      --webroot --webroot-path /var/www/chat.php.spb \
      --domain "$DOMAIN"; then
    die "Не удалось получить сертификат. Проверьте DNS, доступность порта 80 и повторите запуск установщика. Nginx пока оставлен с HTTP-конфигурацией."
  fi
  [[ -f "$cert_dir/fullchain.pem" && -f "$cert_dir/privkey.pem" ]] ||
    die "Certbot завершился, но сертификат не найден в $cert_dir."
}

install_renewal_units() {
  local docker_bin systemctl_bin service_path timer_path
  docker_bin="$(command -v docker)"
  systemctl_bin="$(command -v systemctl)"
  service_path="/etc/systemd/system/${CERTBOT_SERVICE}"
  timer_path="/etc/systemd/system/${CERTBOT_TIMER}"

  cat >"$service_path" <<EOF
# Managed by chat.php.spb installer (install.sh).
[Unit]
Description=Renew chat.php.spb TLS certificate (${DOMAIN})
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=oneshot
TimeoutStartSec=15min
ExecStart=${docker_bin} run --rm --pull=always --network host --label com.chatphpspb.managed=true --label com.chatphpspb.role=certbot -v ${CERTBOT_CONFIG_DIR}:${CERTBOT_CONFIG_DIR} -v ${CERTBOT_WORK_DIR}:${CERTBOT_WORK_DIR} -v ${CERTBOT_LOG_DIR}:${CERTBOT_LOG_DIR} -v ${WEBROOT}:/var/www/chat.php.spb ${CERTBOT_IMAGE} renew --quiet --non-interactive --cert-name ${DOMAIN}
ExecStartPost=${systemctl_bin} reload nginx
EOF

  cat >"$timer_path" <<EOF
# Managed by chat.php.spb installer (install.sh).
[Unit]
Description=Daily renewal of chat.php.spb TLS certificate (${DOMAIN})

[Timer]
OnCalendar=daily
RandomizedDelaySec=3600
Persistent=true

[Install]
WantedBy=timers.target
EOF

  systemctl daemon-reload
  systemctl enable --now "$CERTBOT_TIMER" >/dev/null 2>&1 || die "Не удалось включить таймер автопродления сертификата."
}

print_summary() {
  printf '\n'
  log "Готово. Чат доступен: https://${DOMAIN}"
  printf '\n'
  printf 'Владелец: %s\n' "$OWNER"
  printf '  1. Откройте https://%s/register\n' "$DOMAIN"
  printf '  2. Зарегистрируйте ник «%s» (если ещё не зарегистрирован) и войдите — уровень 1000 будет выдан автоматически.\n' "$OWNER"
  printf '\n'
  printf 'Docker-контейнер: %s\n' "$CONTAINER_NAME"
  printf 'Логи:      docker logs -f %s\n' "$CONTAINER_NAME"
  printf 'Перезапуск: docker restart %s\n' "$CONTAINER_NAME"
  printf 'Данные:    %s\n' "$DATA_DIR"
  printf 'Конфиг:    %s\n' "$CONFIG_FILE"
  printf 'Сертификат: автопродление через systemd-таймер %s\n' "$CERTBOT_TIMER"
  printf '\n'
  printf 'Обновление: повторите запуск установщика — база и прочие контейнеры не удаляются.\n'
  if [[ "$INSTALL_DOCKER" -eq 0 ]]; then
    printf 'Docker уже был установлен — установщик его не переустанавливал и не настраивал.\n'
  fi
  printf '\n'
}

main() {
  parse_args "$@"
  check_host
  detect_docker
  check_existing_systemd_service

  prompt_required DOMAIN "Домен чата (например, chat.example.com)"
  prompt_required OWNER "Ник владельца чата"
  prompt_required EMAIL "E-mail для Let's Encrypt"
  normalize_and_validate
  check_nginx_conflicts

  printf '\n'
  log "Домен: $DOMAIN"
  log "Владелец: $OWNER"
  log "Let's Encrypt e-mail: $EMAIL"
  log "Локальный порт: $PORT"
  printf '\n'

  install_packages
  setup_source
  check_docker_conflicts
  build_image
  stop_old_container
  prepare_config_and_data
  run_container

  write_nginx_bootstrap
  nginx_apply
  open_firewall
  get_certificate
  write_nginx_tls
  nginx_apply
  install_renewal_units

  print_summary
}

main "$@"
