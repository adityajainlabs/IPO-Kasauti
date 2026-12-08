#!/usr/bin/env bash
# Purane release par wapas: /opt/ipo-kasauti/current symlink badalta hai, phir ipo-api restart.
# Timers agle run me khud naya "current" lete hain. DB migrations wapas NAHI hoti (docs/deploy.md).
#
#   sudo bash /opt/ipo-kasauti/current/deploy/rollback.sh            # releases ki list
#   sudo bash /opt/ipo-kasauti/current/deploy/rollback.sh <version>  # dikhaata hai, "yes" ke baad badalta
#   sudo bash .../rollback.sh <version> --yes   # bina sawaal (update.ps1 ka apne-aap rollback)
set -euo pipefail
OPT=/opt/ipo-kasauti
die() { echo "ROKA: $*" >&2; exit 1; }

YES=0
ARGS=()
for a in "$@"; do
  case "$a" in
    --yes) YES=1 ;;
    -*) die "anjaana flag: $a" ;;
    *) ARGS+=("$a") ;;
  esac
done
set -- "${ARGS[@]+"${ARGS[@]}"}"
[ $# -le 1 ] || die "sirf ek version do"

CUR=$(readlink "$OPT/current" 2>/dev/null || true)
if [ $# -eq 0 ]; then
  echo "Releases (naye pehle):"
  for r in $(ls -1t "$OPT/releases" 2>/dev/null); do
    case "$r" in .tmp-*) continue ;; esac
    mark=" "; [ "$OPT/releases/$r" = "$CUR" ] && mark="*"
    echo "  $mark $r"
  done
  echo "(* = abhi chal raha)"
  exit 0
fi
[ "$(id -u)" -eq 0 ] || die "sudo se chalao"
V=$1
[[ "$V" =~ ^[A-Za-z0-9._-]{1,64}$ ]] || die "galat version naam"
REL="$OPT/releases/$V"
[ -x "$REL/bin/api" ] || die "$REL/bin/api nahi; list ke liye bina argument chalao"
[ "$REL" != "$CUR" ] || die "$V pehle se chal raha hai"

echo "current: ${CUR:-(nahi)} -> $REL"
echo "phir: systemctl restart ipo-api (timers agle run me naya current lenge)"
if [ "$YES" -eq 0 ]; then
  read -r -p "Aage badhein? poora 'yes' likho: " ans </dev/tty
  [ "$ans" = "yes" ] || { echo "Ruk gaya. Kuch nahi badla."; exit 1; }
fi

ln -sfn "$REL" "$OPT/.current.tmp"
mv -Tf "$OPT/.current.tmp" "$OPT/current"
systemctl restart ipo-api.service
systemctl --no-pager --lines=0 status ipo-api.service || true
echo "Ho gaya. Jaanch: bash $OPT/current/deploy/smoke-test.sh"
