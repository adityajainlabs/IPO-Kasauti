#!/usr/bin/env bash
# IPO Kasauti backend install / update (Ubuntu 24.04, systemd, Nginx). docs/deploy.md.
#
#   sudo bash deploy/install.sh            # pehle list, phir HAR kadam se pehle alag "yes"
#   sudo bash deploy/install.sh --dry-run  # sirf list, kuch nahi badalta
#
# tar.gz ke andar se chalao (build.ps1 ka bundle: bin/, deploy/, VERSION, SHA256SUMS).
# Dobara chalana safe: jo pehle se sahi hai use chhuta nahi; env files kabhi overwrite nahi.
#
# Kabhi nahi chhuta: ufw, doosri Nginx sites, Nginx ka restart (sirf "nginx -t" pass ho to reload),
# certbot (cert aap docs ke command se lete hain), timers (enable haath se).
set -euo pipefail

APP_USER=ipokasauti
OPT=/opt/ipo-kasauti
ETC=/etc/ipo-kasauti
VAR=/var/lib/ipo-kasauti
UNIT_DIR=/etc/systemd/system
SITE_NAME=ipolagao-api
SITE_AVAIL=/etc/nginx/sites-available/$SITE_NAME
SITE_ENABLED=/etc/nginx/sites-enabled/$SITE_NAME
BACKUP_DIR=/var/backups/ipo-kasauti
DOMAIN=api.ipolagao.com
CERT=/etc/letsencrypt/live/$DOMAIN/fullchain.pem
API_PORT=8000
UNITS=(ipo-api.service ipo-sync.service ipo-sync.timer ipo-allotment.service ipo-allotment.timer)
COMMANDS=(api sync allotment eipo-probe)

DRY_RUN=0
for a in "$@"; do
  case "$a" in
    --dry-run) DRY_RUN=1 ;;
    -h|--help) sed -n '2,12p' "$0"; exit 0 ;;
    *) echo "anjaana argument: $a" >&2; exit 2 ;;
  esac
done

die() { echo "ROKA: $*" >&2; exit 1; }

# ---------------------------------------------------------------- jaanch (kuch nahi badalta)
[ "$(id -u)" -eq 0 ] || die "sudo se chalao: sudo bash deploy/install.sh"
SRC=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
[ -f "$SRC/VERSION" ] || die "$SRC/VERSION nahi: build.ps1 wale tar.gz ke andar se chalao"
VERSION=$(sed -n 's/^version=//p' "$SRC/VERSION")
COMMIT=$(sed -n 's/^commit=//p' "$SRC/VERSION")
[[ "$VERSION" =~ ^[A-Za-z0-9._-]{1,64}$ ]] || die "VERSION file me galat version"
for c in "${COMMANDS[@]}"; do [ -f "$SRC/bin/$c" ] || die "bin/$c nahi"; done
# Bundle ka arch server se mile (warna systemd "Exec format error" deta hai).
ARCH=$(sed -n 's/^arch=//p' "$SRC/VERSION")
case "$(uname -m)" in x86_64) HOST_ARCH=amd64 ;; aarch64|arm64) HOST_ARCH=arm64 ;; *) HOST_ARCH=$(uname -m) ;; esac
[ "${ARCH:-amd64}" = "$HOST_ARCH" ] || die "bundle linux/${ARCH:-amd64} ka hai, server $HOST_ARCH hai: build.ps1 -Arch $HOST_ARCH se dobara banao"
for u in "${UNITS[@]}"; do [ -f "$SRC/deploy/systemd/$u" ] || die "deploy/systemd/$u nahi"; done
(cd "$SRC" && sha256sum --quiet -c SHA256SUMS) || die "SHA256SUMS match nahi: tar.gz dobara copy karo"

command -v systemctl >/dev/null || die "systemd nahi"
command -v nginx >/dev/null || die "nginx nahi mila (is server par pehle se hona chahiye)"
[ -d /etc/nginx/sites-available ] && [ -d /etc/nginx/sites-enabled ] || die "/etc/nginx/sites-available ya sites-enabled nahi"
command -v ss >/dev/null || die "ss (iproute2) nahi"

# Port 8000: khaali, ya hamari hi ipo-api sun rahi ho. Warna ruko.
API_PID=$(systemctl show -p MainPID --value ipo-api.service 2>/dev/null || echo 0)
LISTENERS=$(ss -Hltnp "sport = :$API_PORT" 2>/dev/null || true)
if [ -n "$LISTENERS" ]; then
  others=0
  for pid in $(grep -o 'pid=[0-9]*' <<<"$LISTENERS" | cut -d= -f2 | sort -u); do
    [ "$pid" = "$API_PID" ] || others=1
  done
  if [ "$others" -eq 1 ] || [ "${API_PID:-0}" = "0" ]; then
    echo "Port $API_PORT par koi aur sun raha hai:" >&2
    echo "$LISTENERS" >&2
    die "port $API_PORT khaali karo (ya us app ko doosra port do), phir dobara chalao. Kuch nahi badla."
  fi
fi

# api.env pehle se ho to HOST/PORT wahi hon jo Nginx maanta hai.
env_val() { sed -n "s/^$2=//p" "$1" 2>/dev/null | tail -1; }
if [ -f "$ETC/api.env" ]; then
  h=$(env_val "$ETC/api.env" HOST); p=$(env_val "$ETC/api.env" PORT)
  [ -z "$h" ] || [ "$h" = "127.0.0.1" ] || die "$ETC/api.env me HOST=$h; sirf 127.0.0.1 (bahar Nginx)"
  [ -z "$p" ] || [ "$p" = "$API_PORT" ] || die "$ETC/api.env me PORT=$p; Nginx $API_PORT par bhejta hai"
fi
# Env "bhari" hai: zaroori naam khaali nahi.
filled() { local f=$1; shift; [ -f "$f" ] || return 1; for n in "$@"; do [ -n "$(env_val "$f" "$n")" ] || return 1; done; }

# Nginx ka kaunsa roop: cert ho to HTTPS, warna sirf 80 (certbot ke liye).
if [ -f "$CERT" ]; then SITE_SRC="$SRC/deploy/nginx/$SITE_NAME.conf"; SITE_MODE="HTTPS (cert mila)"
else SITE_SRC="$SRC/deploy/nginx/$SITE_NAME.http.conf"; SITE_MODE="sirf HTTP port 80 (cert abhi nahi)"; fi
[ -f "$SITE_SRC" ] || die "$SITE_SRC nahi"

# ---------------------------------------------------------------- kya badlega
PLAN=()
CHANGED_FILES=()
add() { PLAN+=("$1"); }
file_state() { # src dst -> NEW / SAME / CHANGE
  if [ ! -e "$2" ]; then echo NEW; elif cmp -s "$1" "$2"; then echo SAME; else echo CHANGE; fi
}

id "$APP_USER" >/dev/null 2>&1 && add "SAME    user $APP_USER" || add "NEW     system user $APP_USER (login nahi, home nahi)"
for d in "$OPT/releases" "$ETC" "$VAR" "$BACKUP_DIR"; do
  [ -d "$d" ] && add "SAME    dir $d" || add "NEW     dir $d"
done

REL="$OPT/releases/$VERSION"
if [ -d "$REL" ]; then
  for c in "${COMMANDS[@]}"; do cmp -s "$SRC/bin/$c" "$REL/bin/$c" || die "$REL pehle se hai par bin/$c alag; naya version naam do"; done
  add "SAME    release $REL"
else
  add "NEW     release $REL (commit $COMMIT)"
fi
CUR=$(readlink "$OPT/current" 2>/dev/null || true)
if [ "$CUR" = "$REL" ]; then add "SAME    $OPT/current -> $REL"
else add "CHANGE  $OPT/current: ${CUR:-(nahi)} -> $REL"; fi

for e in api sync allotment; do
  [ -f "$ETC/$e.env" ] && add "KEEP    $ETC/$e.env (kabhi overwrite nahi)" || add "NEW     $ETC/$e.env (khaali example, 600; aapko bharna hai)"
done

for u in "${UNITS[@]}"; do
  s=$(file_state "$SRC/deploy/systemd/$u" "$UNIT_DIR/$u"); add "$(printf '%-7s' "$s") $UNIT_DIR/$u"
  [ "$s" = CHANGE ] && CHANGED_FILES+=("$SRC/deploy/systemd/$u|$UNIT_DIR/$u")
done

SITE_STATE=$(file_state "$SITE_SRC" "$SITE_AVAIL")
add "$(printf '%-7s' "$SITE_STATE") $SITE_AVAIL  [$SITE_MODE]"
[ "$SITE_STATE" = CHANGE ] && CHANGED_FILES+=("$SITE_SRC|$SITE_AVAIL")
if [ -L "$SITE_ENABLED" ] && [ "$(readlink "$SITE_ENABLED")" = "$SITE_AVAIL" ]; then add "SAME    $SITE_ENABLED -> $SITE_AVAIL"
elif [ -e "$SITE_ENABLED" ]; then die "$SITE_ENABLED pehle se hai par hamara symlink nahi; haath se dekho"
else add "NEW     $SITE_ENABLED -> $SITE_AVAIL"; fi
NGINX_TOUCH=0
{ [ "$SITE_STATE" != SAME ] || [ ! -L "$SITE_ENABLED" ]; } && NGINX_TOUCH=1

# ipo-api restart sirf jab api.env bhari ho. Timers install.sh KABHI enable nahi karti (docs/deploy.md).
API_READY=0
filled "$ETC/api.env" DATABASE_URL AUTH_ISSUER && API_READY=1
API_ACTIVE=0
systemctl is-active --quiet ipo-api.service && API_ACTIVE=1

need_dirs=0; id "$APP_USER" >/dev/null 2>&1 || need_dirs=1
for d in "$OPT/releases" "$ETC" "$VAR" "$BACKUP_DIR"; do [ -d "$d" ] || need_dirs=1; done
need_rel=0; [ -d "$REL" ] || need_rel=1
need_env=0; for e in api sync allotment; do [ -f "$ETC/$e.env" ] || need_env=1; done
need_units=0; for u in "${UNITS[@]}"; do cmp -s "$SRC/deploy/systemd/$u" "$UNIT_DIR/$u" || need_units=1; done
systemctl is-enabled --quiet ipo-api.service 2>/dev/null || need_units=1
need_link=0; [ "$CUR" = "$REL" ] || need_link=1
need_restart=0; [ "$API_READY" -eq 1 ] && { [ "$need_link" -eq 1 ] || [ "$API_ACTIVE" -eq 0 ]; } && need_restart=1

ACTIONS=()
[ "$need_dirs" -eq 1 ] && ACTIONS+=("user $APP_USER + dirs")
[ "$need_rel" -eq 1 ] && ACTIONS+=("release $REL copy")
[ "$need_env" -eq 1 ] && ACTIONS+=("khaali env files (600) jo nahi hain")
[ "$need_units" -eq 1 ] && ACTIONS+=("systemd units copy + daemon-reload + ipo-api enable (boot par; abhi start nahi)")
[ "$need_link" -eq 1 ] && ACTIONS+=("$OPT/current -> $REL")
if [ "$need_restart" -eq 1 ]; then ACTIONS+=("ipo-api restart (naya version)")
elif [ "$API_READY" -eq 0 ]; then ACTIONS+=("ipo-api START NAHI: $ETC/api.env khaali")
fi
[ "$NGINX_TOUCH" -eq 1 ] && ACTIONS+=("nginx: $SITE_NAME ka backup -> nayi file -> nginx -t -> pass ho to reload (restart nahi); fail ho to purani wapas")
ACTIONS+=("timers (ipo-sync, ipo-allotment): enable NAHI (haath se, docs/deploy.md)")

echo "IPO Kasauti install: version $VERSION (commit $COMMIT)"
echo "Port $API_PORT: $([ -n "$LISTENERS" ] && echo 'hamari ipo-api sun rahi hai' || echo khaali)"
echo
echo "Files / dirs:"
printf '  %s\n' "${PLAN[@]}"
echo
echo "Kadam (har ek se pehle alag 'yes' maanga jaayega):"
printf '  - %s\n' "${ACTIONS[@]}"
for pair in "${CHANGED_FILES[@]}"; do
  echo; echo "Badlaav: ${pair#*|}"
  diff -u "${pair#*|}" "${pair%%|*}" || true
done
echo
echo "Nahi chhuta: ufw, doosri Nginx sites, certbot, timers, purani releases, $ETC ki bhari env files."

if [ "$DRY_RUN" -eq 1 ]; then echo; echo "--dry-run: kuch nahi badla."; exit 0; fi

# ---------------------------------------------------------------- badlaav (har kadam se pehle confirm)
DONE=()
confirm() {
  local ans
  echo
  read -r -p ">> $1 -- poora 'yes' likho (kuch aur = ruk jao): " ans </dev/tty
  if [ "$ans" != "yes" ]; then
    echo "Ruk gaya. Ab tak ho chuka: ${DONE[*]:-kuch nahi}."
    exit 1
  fi
}

if [ "$need_dirs" -eq 1 ]; then
  confirm "user $APP_USER (login nahi) aur dirs $OPT, $ETC (700), $VAR, $BACKUP_DIR banaun?"
  id "$APP_USER" >/dev/null 2>&1 || useradd --system --no-create-home --home-dir "$VAR" --shell /usr/sbin/nologin "$APP_USER"
  install -d -m 755 -o root -g root "$OPT" "$OPT/releases"
  install -d -m 700 -o root -g root "$ETC" "$BACKUP_DIR"
  install -d -m 700 -o "$APP_USER" -g "$APP_USER" "$VAR"
  DONE+=("user/dirs")
fi

if [ "$need_rel" -eq 1 ]; then
  confirm "release $REL copy karun (bin/ + deploy/)?"
  TMP="$OPT/releases/.tmp-$VERSION"
  rm -rf "$TMP"
  install -d -m 755 "$TMP/bin" "$TMP/deploy"
  for c in "${COMMANDS[@]}"; do install -m 755 -o root -g root "$SRC/bin/$c" "$TMP/bin/$c"; done
  cp -r "$SRC/deploy/." "$TMP/deploy/"
  chmod 755 "$TMP"/deploy/*.sh
  install -m 644 "$SRC/VERSION" "$TMP/VERSION"
  mv "$TMP" "$REL"
  DONE+=("release")
fi

if [ "$need_env" -eq 1 ]; then
  confirm "jo env files nahi hain unhe khaali example se banaun ($ETC/*.env, 600; maujooda kabhi nahi badlegi)?"
  for e in api sync allotment; do
    [ -f "$ETC/$e.env" ] || install -m 600 -o root -g root "$SRC/deploy/$e.env.example" "$ETC/$e.env"
  done
  DONE+=("env files")
fi

if [ "$need_units" -eq 1 ]; then
  confirm "systemd units copy + daemon-reload + ipo-api enable (sirf boot ke liye; timers enable NAHI)?"
  for u in "${UNITS[@]}"; do install -m 644 -o root -g root "$SRC/deploy/systemd/$u" "$UNIT_DIR/$u"; done
  systemctl daemon-reload
  systemctl enable ipo-api.service >/dev/null
  DONE+=("units")
fi

if [ "$need_link" -eq 1 ]; then
  confirm "$OPT/current -> $REL karun?"
  # current symlink atomic (rollback.sh bhi yahi karta hai).
  ln -sfn "$REL" "$OPT/.current.tmp"
  mv -Tf "$OPT/.current.tmp" "$OPT/current"
  DONE+=("current symlink")
fi

if [ "$need_restart" -eq 1 ]; then
  confirm "ipo-api restart karun (naya version, $ETC/api.env se)?"
  systemctl restart ipo-api.service
  DONE+=("ipo-api restart")
fi

if [ "$NGINX_TOUCH" -eq 1 ]; then
  confirm "nginx: $SITE_AVAIL likhun + symlink, phir nginx -t, pass ho to reload (doosri sites nahi chhuti)?"
  STAMP=$(date +%Y%m%d-%H%M%S)
  HAD_FILE=0; HAD_LINK=0
  if [ -f "$SITE_AVAIL" ]; then cp -p "$SITE_AVAIL" "$BACKUP_DIR/$SITE_NAME.$STAMP"; HAD_FILE=1; fi
  [ -L "$SITE_ENABLED" ] && HAD_LINK=1
  install -m 644 -o root -g root "$SITE_SRC" "$SITE_AVAIL"
  [ -L "$SITE_ENABLED" ] || ln -s "$SITE_AVAIL" "$SITE_ENABLED"
  if nginx -t; then
    systemctl reload nginx
    echo "nginx: reload ho gaya."
    DONE+=("nginx")
  else
    echo "nginx -t FAIL: purani haalat wapas kar raha hoon (reload nahi kiya)." >&2
    if [ "$HAD_FILE" -eq 1 ]; then cp -p "$BACKUP_DIR/$SITE_NAME.$STAMP" "$SITE_AVAIL"; else rm -f "$SITE_AVAIL"; fi
    [ "$HAD_LINK" -eq 1 ] || rm -f "$SITE_ENABLED"
    nginx -t || echo "nginx -t ab bhi fail: ye pehle se tha, hamari file wapas ho chuki hai." >&2
    die "nginx config nahi lagi. Upar ka error dekho."
  fi
fi

echo
echo "Ho gaya: ${DONE[*]:-kuch badalne ki zaroorat nahi thi}. current -> $(readlink "$OPT/current" 2>/dev/null || echo '(nahi)')"
[ "$API_READY" -eq 1 ] || echo "Agla kadam: sudo nano $ETC/api.env bharo, phir: sudo systemctl start ipo-api"
[ -f "$CERT" ] || echo "HTTPS: docs/deploy.md ka certbot step, phir install.sh dobara (HTTPS config lagegi)."
echo "Timers band hain (rehne do). Sync/allotment: api.env me JOBS_ENABLED=true (docs/deploy.md 4.1), API ke hi NSE session se."
echo "Jaanch: bash $OPT/current/deploy/smoke-test.sh http://127.0.0.1:$API_PORT"
