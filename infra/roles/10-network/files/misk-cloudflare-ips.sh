#!/usr/bin/env bash
# Keep the nftables sets `cloudflare4` / `cloudflare6` equal to the published
# Cloudflare edge ranges, and persist them so a reboot does not leave the
# strict origin rule pointing at empty sets.
#
# Safety:
#   * the downloaded lists are validated (known prefix, plausible size) before
#     anything is touched;
#   * `nft -f` applies the whole change as one transaction, so a bad file
#     leaves the current sets untouched;
#   * a 5-minute rollback timer restores the previous lists if this run dies.
set -euo pipefail

SETS_FILE=/etc/misk/cloudflare-sets.nft
STATE_DIR=/var/lib/misk
LIST4=$STATE_DIR/cloudflare4.txt
LIST6=$STATE_DIR/cloudflare6.txt
PREV4=$STATE_DIR/cloudflare4.prev
PREV6=$STATE_DIR/cloudflare6.prev

apply() { # $1 = v4 list, $2 = v6 list
  local v4="$1" v6="$2"
  {
    echo "flush set inet misk cloudflare4"
    awk 'NF { printf "add element inet misk cloudflare4 { %s }\n", $1 }' <<<"$v4"
    echo "flush set inet misk cloudflare6"
    awk 'NF { printf "add element inet misk cloudflare6 { %s }\n", $1 }' <<<"$v6"
  } | nft -f -
}

render() { # $1 = v4 list, $2 = v6 list -> file body for `include`
  awk 'NF { printf "add element inet misk cloudflare4 { %s }\n", $1 }' <<<"$1"
  awk 'NF { printf "add element inet misk cloudflare6 { %s }\n", $1 }' <<<"$2"
}

table_exists() {
  nft list table inet misk >/dev/null 2>&1
}

install -d -m 0755 /etc/misk "$STATE_DIR"

if [ "${1:-}" = "--restore" ]; then
  if [ -s "$PREV4" ] && [ -s "$PREV6" ] && table_exists; then
    apply "$(cat "$PREV4")" "$(cat "$PREV6")"
    render "$(cat "$PREV4")" "$(cat "$PREV6")" > "$SETS_FILE"
    echo "restored previous Cloudflare ranges" >&2
  fi
  exit 0
fi

v4="$(curl -fsS --max-time 30 https://www.cloudflare.com/ips-v4)"
v6="$(curl -fsS --max-time 30 https://www.cloudflare.com/ips-v6)"

grep -qx '173\.245\.48\.0/20' <<<"$v4" || { echo "unexpected ipv4 list, refusing" >&2; exit 1; }
grep -qx '2606:4700::/32' <<<"$v6" || { echo "unexpected ipv6 list, refusing" >&2; exit 1; }
[ "$(grep -c . <<<"$v4")" -ge 10 ] || { echo "ipv4 list too short, refusing" >&2; exit 1; }
[ "$(grep -c . <<<"$v6")" -ge 4 ] || { echo "ipv6 list too short, refusing" >&2; exit 1; }

# Keep the previous known-good lists for the rollback path.
[ -s "$LIST4" ] && cp -f "$LIST4" "$PREV4"
[ -s "$LIST6" ] && cp -f "$LIST6" "$PREV6"

if table_exists && [ -s "$PREV4" ] && [ -s "$PREV6" ]; then
  systemd-run --on-active=5min --unit=misk-rollback-cf --collect \
    /usr/local/sbin/misk-cloudflare-ips.sh --restore >/dev/null 2>&1 || true
fi

# On a fresh host the table may not exist yet: only the persisted file is
# written, and misk-firewall.service loads the elements on its first start.
if table_exists; then
  apply "$v4" "$v6"
  # Capture the listing first: `nft ... | grep -q` lets grep exit early,
  # SIGPIPE kills nft, and pipefail turns that into a false failure.
  live4="$(nft list set inet misk cloudflare4)"
  live6="$(nft list set inet misk cloudflare6)"
  grep -q 'elements' <<<"$live4" || {
    echo "cloudflare4 ended up empty" >&2
    exit 1
  }
  grep -q 'elements' <<<"$live6" || {
    echo "cloudflare6 ended up empty" >&2
    exit 1
  }
fi

tmp="$SETS_FILE.new"
render "$v4" "$v6" > "$tmp"
mv -f "$tmp" "$SETS_FILE"
printf '%s\n' "$v4" > "$LIST4"
printf '%s\n' "$v6" > "$LIST6"

systemctl stop misk-rollback-cf.timer 2>/dev/null || true
echo "cloudflare ranges updated: $(grep -c . <<<"$v4") v4, $(grep -c . <<<"$v6") v6"
