#!/usr/bin/env bash
# eipo-probe server se, service jaise hi user aur env ke saath (NSE login hota hai!).
# Sirf project owner ki haan ke baad chalao: 5 galat login = NSE account lock.
#
#   sudo bash /opt/ipo-kasauti/current/deploy/probe.sh            # login + ipomaster
#   sudo bash /opt/ipo-kasauti/current/deploy/probe.sh --symbol X
#
# Credentials /etc/ipo-kasauti/sync.env se, systemd ke zariye: command line / ps me nahi aate.
# Wahi login-failure counter (/var/lib/ipo-kasauti). Probe login se pehle khud "yes" maangta hai.
# Jawab /var/lib/ipo-kasauti/eipo_samples/ me save ho sakte hain: server se bahar copy mat karo.
set -euo pipefail
[ "$(id -u)" -eq 0 ] || { echo "sudo se chalao" >&2; exit 1; }
[ -s /etc/ipo-kasauti/sync.env ] || { echo "/etc/ipo-kasauti/sync.env khaali/nahi" >&2; exit 1; }
exec systemd-run --quiet --pty --wait --collect \
  --uid=ipokasauti --gid=ipokasauti \
  -p EnvironmentFile=/etc/ipo-kasauti/sync.env \
  -p WorkingDirectory=/var/lib/ipo-kasauti \
  -p NoNewPrivileges=true -p ProtectSystem=strict -p ProtectHome=true -p PrivateTmp=true \
  -p ReadWritePaths=/var/lib/ipo-kasauti -p UMask=0077 \
  /opt/ipo-kasauti/current/bin/eipo-probe "$@"
