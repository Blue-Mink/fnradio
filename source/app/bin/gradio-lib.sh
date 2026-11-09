#!/bin/bash
# gradio-lib.sh — fnradio Go 原生版生命周期共用工具（被 cmd/* source）
# v2.0：去 Docker/Python/venv/patch，单 Go 二进制形态
GRADIO_NAME="fnradio"
GRADIO_DISPLAY="世界之声"
GRADIO_DEFAULT_PORT=32678
GRADIO_GW_PREFIX="/app/$GRADIO_NAME"
GRADIO_GW_SOCK_NAME="gr-gw.sock"

gradio_log() {
    echo "$*"
    [ -n "${TRIM_TEMP_LOGFILE:-}" ] && echo "[$(date '+%F %T')] $*" >>"$TRIM_TEMP_LOGFILE" 2>/dev/null
    return 0
}
gradio_fail() { gradio_log "ERROR: $*"; exit 1; }

gradio_valid_port() {
    case "$1" in ''|*[!0-9]*) return 1 ;; esac
    [ "$1" -ge 1 ] && [ "$1" -le 65535 ]
}

# payload 目录（含 bin/fnradio）
gradio_find_payload() {
    local d
    for d in "${TRIM_PKGDIR:-}" "${TRIM_APPDEST:-}" \
             /var/apps/$GRADIO_NAME/target /var/apps/$GRADIO_NAME \
             /vol1/@appcenter/$GRADIO_NAME; do
        [ -n "$d" ] && [ -x "$d/bin/fnradio" ] && { echo "$d"; return 0; }
    done
    return 1
}

gradio_pkgvar() {
    [ -n "${TRIM_PKGVAR:-}" ] && { echo "$TRIM_PKGVAR"; return; }
    [ -e "/var/apps/$GRADIO_NAME/var" ] && { echo "/var/apps/$GRADIO_NAME/var"; return; }
    echo "/vol1/@appdata/$GRADIO_NAME"
}

gradio_etc() {
    [ -n "${TRIM_PKGETC:-}" ] && { echo "$TRIM_PKGETC"; return; }
    [ -d "/var/apps/$GRADIO_NAME/etc" ] && { echo "/var/apps/$GRADIO_NAME/etc"; return; }
    echo "/vol1/@appconf/$GRADIO_NAME"
}

# ---- 端口读取优先级：持久 port.conf > 已安装 ui/config > 默认 ----
gradio_read_port() {
    local pf port="" uic
    pf="$(gradio_etc)/port.conf"
    [ -f "$pf" ] && port=$(tr -dc '0-9' < "$pf")
    if [ -z "$port" ]; then
        for uic in "$(gradio_find_payload)/ui/config" \
                   "/var/apps/$GRADIO_NAME/target/ui/config" \
                   "/vol1/@appcenter/$GRADIO_NAME/ui/config"; do
            [ -f "$uic" ] || continue
            port=$(grep -oE '"port": *"[0-9]+"' "$uic" | grep -oE '[0-9]+' | head -1)
            [ -n "$port" ] && break
        done
    fi
    gradio_valid_port "$port" || port="$GRADIO_DEFAULT_PORT"
    echo "$port"
}

gradio_write_port() {
    local etc; etc="$(gradio_etc)"
    mkdir -p "$etc" 2>/dev/null
    echo "$1" > "$etc/port.conf"
    return 0
}

# ---- 数据目录：持久 data_dir.conf > 默认 ${TRIM_PKGVAR}/data ----
gradio_read_data_dir() {
    local df data_dir=""
    df="$(gradio_etc)/data_dir.conf"
    [ -f "$df" ] && data_dir=$(tr -d '\n' < "$df")
    case "$data_dir" in /*) : ;; *) data_dir="$(gradio_pkgvar)/data" ;; esac
    echo "$data_dir"
}

gradio_write_data_dir() {
    local etc; etc="$(gradio_etc)"
    mkdir -p "$etc" 2>/dev/null
    echo "$1" > "$etc/data_dir.conf"
    return 0
}

# ---- 直播流代理回退：持久 proxy.conf（空 = 禁用，仅 NAS 直连）----
gradio_read_proxy() {
    local pf; pf="$(gradio_etc)/proxy.conf"
    [ -f "$pf" ] || return 0
    tr -d '\r\n' < "$pf"
}

gradio_fix_ui_config() {
    local uic; uic="$(gradio_find_payload)/ui/config"
    [ -f "$uic" ] || return 0
    sed -i "s/\"port\": *\"[0-9]*\"/\"port\": \"$1\"/g; s/\"protocol\": *\"\"/\"protocol\": \"http\"/g" "$uic"
    return 0
}

# ---- AppCenter DB 同步（service_url / status / trim_sac.entry）----
gradio_db_once() {
    command -v psql >/dev/null 2>&1 || return 0
    local port="$1"
    psql -h /var/run/postgresql -d appcenter -U postgres -v ON_ERROR_STOP=0 >/dev/null 2>&1 <<SQL || true
UPDATE app
   SET service_url='http://' || chr(36) || '{host}:${port}/',
       status='running', is_stop=true, is_uninstall=true, updated_at=now()
 WHERE app_name='${GRADIO_NAME}';
INSERT INTO system_config(type,k,v)
SELECT 'appAutoUpdate','${GRADIO_NAME}','false'
 WHERE NOT EXISTS (SELECT 1 FROM system_config WHERE type='appAutoUpdate' AND k='${GRADIO_NAME}');
SQL
    psql -h /var/run/postgresql -d trim_sac -U postgres -v ON_ERROR_STOP=0 >/dev/null 2>&1 <<SQL || true
UPDATE entry
   SET url='{"protocol":"http","port":"${port}","path":"/"}', updated_at=now()
 WHERE app_name='${GRADIO_NAME}' AND service_name='${GRADIO_NAME}.Application';
SQL
    return 0
}

gradio_sync_db() {
    local port="$1"
    gradio_db_once "$port"
    (
        for d in 3 8 15; do
            sleep "$d"
            gradio_db_once "$port"
        done
    ) >/dev/null 2>&1 &
    return 0
}
