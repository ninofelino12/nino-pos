#!/usr/bin/env bash
# Menjalankan FELINO POS lalu membuka browser.
# Pemakaian: ./run.sh            (jalan + buka browser)
#            ./run.sh stop       (hentikan server)
#            ./run.sh nobrowser  (jalan tanpa membuka browser)
set -euo pipefail
cd "$(dirname "$0")"

PORT="${PORT:-8080}"
DATA_DIR="${DATA_DIR:-data}"
PID_FILE="$DATA_DIR/server.pid"
LOG_FILE="$DATA_DIR/server.log"
BIN="./felino-pos"
URL="http://localhost:${PORT}"

if [ "${1:-}" = "stop" ]; then
  if [ -f "$PID_FILE" ] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null; then
    kill "$(cat "$PID_FILE")" 2>/dev/null || true
  fi
  pkill -f "./felino-pos" 2>/dev/null || true
  rm -f "$PID_FILE"
  echo "Server FELINO POS dihentikan."
  exit 0
fi

mkdir -p "$DATA_DIR"

# Hentikan server lama jika masih jalan (agar binary bisa diganti).
if [ -f "$PID_FILE" ] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null; then
  kill "$(cat "$PID_FILE")" 2>/dev/null || true
  sleep 0.5
fi
pkill -f "./felino-pos" 2>/dev/null || true
sleep 0.3

echo "Membangun FELINO POS..."
go build -o "$BIN" ./cmd/server

echo "Menjalankan server di ${URL} ..."
PORT="$PORT" DATA_DIR="$DATA_DIR" nohup "$BIN" >"$LOG_FILE" 2>&1 &
echo $! >"$PID_FILE"

# Tunggu server siap (maks 30 detik).
for i in $(seq 1 60); do
  if curl -s -o /dev/null --max-time 1 "${URL}/login"; then
    break
  fi
  if ! kill -0 "$(cat "$PID_FILE")" 2>/dev/null; then
    echo "Server gagal start. Log:"
    tail -20 "$LOG_FILE"
    exit 1
  fi
  sleep 0.5
done

if ! curl -s -o /dev/null --max-time 1 "${URL}/login"; then
  echo "Server tidak merespons di ${URL}. Lihat $LOG_FILE"
  exit 1
fi

echo "Server siap. Login: admin@kasir.com / admin123"
echo "Log: $LOG_FILE  |  Stop: ./run.sh stop"

if [ "${1:-}" != "nobrowser" ]; then
  open_browser() {
    if [ -n "${BROWSER:-}" ] && command -v "$BROWSER" >/dev/null 2>&1; then
      "$BROWSER" "$URL" >/dev/null 2>&1 &
    elif grep -qi microsoft /proc/version 2>/dev/null && command -v cmd.exe >/dev/null 2>&1; then
      cmd.exe /c start "" "$URL" >/dev/null 2>&1
    elif command -v wslview >/dev/null 2>&1; then
      wslview "$URL" >/dev/null 2>&1 &
    elif command -v xdg-open >/dev/null 2>&1; then
      xdg-open "$URL" >/dev/null 2>&1 &
    elif command -v open >/dev/null 2>&1; then
      open "$URL" >/dev/null 2>&1 &
    elif command -v python3 >/dev/null 2>&1; then
      python3 -m webbrowser "$URL" >/dev/null 2>&1 &
    else
      echo "Tidak menemukan perintah pembuka browser. Buka manual: $URL"
      return 0
    fi
    echo "Membuka browser: $URL"
  }
  open_browser
fi
