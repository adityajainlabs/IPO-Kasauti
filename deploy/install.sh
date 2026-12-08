#!/usr/bin/env bash
# IPO Kasauti backend install / update (Ubuntu 24.04, systemd, Nginx). docs/deploy.md.
#
#   sudo bash deploy/install.sh            # pehle list dikhata hai, "yes" ke baad hi badlaav
#   sudo bash deploy/install.sh --dry-run  # sirf list, kuch nahi badalta
#
# tar.gz ke andar se chalao (build.ps1 ka bundle: bin/, deploy/, VERSION, SHA256SUMS).
# Dobara chalana safe: jo pehle se sahi hai use chhuta nahi; env files kabhi overwrite nahi.
#
# Kabhi nahi chhuta: ufw, doosri Nginx sites, Nginx ka restart (sirf "nginx -t" pass ho to reload),
# certbot (cert aap docs ke command se lete hain).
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

# Services: env bhari ho tabhi chalu (khaali env = har run fail).
API_READY=0; SYNC_READY=0; ALLOT_READY=0
filled "$ETC/api.env" DATABASE_URL AUTH_ISSUER && API_READY=1
filled "$ETC/sync.env" SYNC_DATABASE_URL NSE_MEMBER NSE_LOGIN_ID NSE_PASSWORD EIPO_ENV && SYNC_READY=1
filled "$ETC/allotment.env" DATABASE_APP_URL NSE_MEMBER NSE_LOGIN_ID NSE_PASSWORD EIPO_ENV && ALLOT_READY=1

ACTIONS=("systemctl daemon-reload")
if [ "$API_READY" -eq 1 ]; then ACTIONS+=("ipo-api: enable + restart (naya version)")
else ACTIONS+=("ipo-api: enable, START NAHI ($ETC/api.env khaali; bharke install.sh dobara)"); fi
if [ "$SYNC_READY" -eq 1 ]; then ACTIONS+=("ipo-sync.timer: enable --now (agle slot par NSE se login karega)")
else ACTIONS+=("ipo-sync.timer: band rahega ($ETC/sync.env khaali)"); fi
if [ "$ALLOT_READY" -eq 1 ]; then ACTIONS+=("ipo-allotment.timer: enable --now (19:30/21:30 IST NSE se login)")
else ACTIONS+=("ipo-allotment.timer: band rahega ($ETC/allotment.env khaali)"); fi
if [ "$NGINX_TOUCH" -eq 1 ]; then ACTIONS+=("nginx: purani $SITE_NAME ka backup -> nginx -t -> pass ho to reload (restart nahi); fail ho to purani wapas")
else ACTIONS+=("nginx: kuch nahi (site pehle se yahi)"); fi

echo "IPO Kasauti install: version $VERSION (commit $COMMIT)"
echo "Port $API_PORT: $([ -n "$LISTENERS" ] && echo 'hamari ipo-api sun rahi hai' || echo khaali)"
echo
echo "Files / dirs:"
printf '  %s\n' "${PLAN[@]}"
echo
echo "Kaam:"
printf '  - %s\n' "${ACTIONS[@]}"
for pair in "${CHANGED_FILES[@]}"; do
  echo; echo "Badlaav: ${pair#*|}"
  diff -u "${pair#*|}" "${pair%%|*}" || true
done
echo
echo "Nahi chhuta: ufw, doosri Nginx sites, certbot, purani releases, $ETC ki bhari env files."

if [ "$DRY_RUN" -eq 1 ]; then echo; echo "--dry-run: kuch nahi badla."; exit 0; fi
echo
read -r -p "Aage badhein? poora 'yes' likho: " ans </dev/tty
[ "$ans" = "yes" ] || { echo "Ruk gaya. Kuch nahi badla."; exit 1; }

# ---------------------------------------------------------------- badlaav
id "$APP_USER" >/dev/null 2>&1 || useradd --system --no-create-home --home-dir "$VAR" --shell /usr/sbin/nologin "$APP_USER"
install -d -m 755 -o root -g root "$OPT" "$OPT/releases"
install -d -m 700 -o root -g root "$ETC" "$BACKUP_DIR"
install -d -m 700 -o "$APP_USER" -g "$APP_USER" "$VAR"

if [ ! -d "$REL" ]; then
  TMP="$OPT/releases/.tmp-$VERSION"
  rm -rf "$TMP"
  install -d -m 755 "$TMP/bin" "$TMP/deploy"
  for c in "${COMMANDS[@]}"; do install -m 755 -o root -g root "$SRC/bin/$c" "$TMP/bin/$c"; done
  cp -r "$SRC/deploy/." "$TMP/deploy/"
  chmod 755 "$TMP"/deploy/*.sh
  install -m 644 "$SRC/VERSION" "$TMP/VERSION"
  mv "$TMP" "$REL"
fi

for e in api sync allotment; do
  [ -f "$ETC/$e.env" ] || install -m 600 -o root -g root "$SRC/deploy/$e.env.example" "$ETC/$e.env"
done

for u in "${UNITS[@]}"; do install -m 644 -o root -g root "$SRC/deploy/systemd/$u" "$UNIT_DIR/$u"; done

# current symlink atomic (rollback.sh bhi yahi karta hai).
ln -sfn "$REL" "$OPT/.current.tmp"
mv -Tf "$OPT/.current.tmp" "$OPT/current"

systemctl daemon-reload
systemctl enable ipo-api.service >/dev/null
[ "$API_READY" -eq 1 ] && systemctl restart ipo-api.service
[ "$SYNC_READY" -eq 1 ] && systemctl enable --now ipo-sync.timer >/dev/null
[ "$ALLOT_READY" -eq 1 ] && systemctl enable --now ipo-allotment.timer >/dev/null

if [ "$NGINX_TOUCH" -eq 1 ]; then
  STAMP=$(date +%Y%m%d-%H%M%S)
  HAD_FILE=0; HAD_LINK=0
  if [ -f "$SITE_AVAIL" ]; then cp -p "$SITE_AVAIL" "$BACKUP_DIR/$SITE_NAME.$STAMP"; HAD_FILE=1; fi
  [ -L "$SITE_ENABLED" ] && HAD_LINK=1
  install -m 644 -o root -g root "$SITE_SRC" "$SITE_AVAIL"
  [ -L "$SITE_ENABLED" ] || ln -s "$SITE_AVAIL" "$SITE_ENABLED"
  if nginx -t; then
    systemctl reload nginx
    echo "nginx: reload ho gaya."
  else
    echo "nginx -t FAIL: purani haalat wapas kar raha hoon (reload nahi kiya)." >&2
    if [ "$HAD_FILE" -eq 1 ]; then cp -p "$BACKUP_DIR/$SITE_NAME.$STAMP" "$SITE_AVAIL"; else rm -f "$SITE_AVAIL"; fi
    [ "$HAD_LINK" -eq 1 ] || rm -f "$SITE_ENABLED"
    nginx -t || echo "nginx -t ab bhi fail: ye pehle se tha, hamari file wapas ho chuki hai." >&2
    die "nginx config nahi lagi. Upar ka error dekho."
  fi
fi

echo
echo "Ho gaya: $OPT/current -> $REL"
[ "$API_READY" -eq 1 ] || echo "Agla kadam: sudo nano $ETC/api.env (aur sync.env, allotment.env), phir install.sh dobara."
[ -f "$CERT" ] || echo "HTTPS: docs/deploy.md ka certbot step, phir install.sh dobara (HTTPS config lagegi)."
echo "Jaanch: bash $OPT/current/deploy/smoke-test.sh http://127.0.0.1:$API_PORT"
