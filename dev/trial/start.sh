#!/bin/sh
# Starts the trial inside its container (README.md).
set -eu

case "${TRIAL_IP:-}" in
"" | *[!0-9.]*)
	echo "Set TRIAL_IP to this laptop's address on your Wi-Fi, for example 192.168.1.10" >&2
	exit 1
	;;
esac

# sslip.io is a public name service: 192-168-1-10.sslip.io, and every name under it,
# points to 192.168.1.10, so phones find the laptop without any setting.
MENULY_DOMAIN="$(echo "$TRIAL_IP" | tr . -).sslip.io"
export MENULY_DOMAIN MENULY_ENV=local MENULY_ORIGIN_PORT=8443
# Where the worker writes the public pictures and Caddy reads them.
export MENULY_MEDIA_DIR=/srv/media
# The built public menu page, which the API fills.
export MENULY_PUBLIC_MENU_DIR=/srv/public-menu

menuly db roles
menuly migrate up
sql() { psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -qAt -c "$1"; }
if [ -z "$(sql "SELECT 1 FROM restaurants WHERE slug = 'e2e-cafe'")" ]; then
	menuly seed e2e >/dev/null
	# The test restaurant's dishes are approved and its prices include tax, so that
	# ordering can be switched on at once.
	sql "UPDATE menu_item_revisions v SET state = 'approved' FROM restaurants r
	      WHERE r.id = v.restaurant_id AND r.slug = 'e2e-cafe' AND v.state = 'draft';
	     UPDATE menu_items i SET approved_revision_id = v.id
	       FROM menu_item_revisions v JOIN restaurants r ON r.id = v.restaurant_id
	      WHERE v.item_id = i.id AND r.slug = 'e2e-cafe' AND v.state = 'approved';
	     UPDATE restaurants SET tax_display = 'inclusive' WHERE slug = 'e2e-cafe';"
fi

# Their logs go to files, so that the addresses below stay on the screen.
MENULY_HTTP_ADDR=127.0.0.1:8081 menuly worker >/tmp/worker.log 2>&1 &
MENULY_HTTP_ADDR=127.0.0.1:8080 menuly serve >/tmp/api.log 2>&1 &
for _ in $(seq 60); do
	wget -qO /dev/null http://127.0.0.1:8080/health/ready 2>/dev/null && break
	sleep 1
done
if ! wget -qO /dev/null http://127.0.0.1:8080/health/ready; then
	cat /tmp/api.log >&2
	exit 1
fi

cat <<TEXT

  Menuly is ready. On this laptop open:  https://app.$MENULY_DOMAIN:8443
  Owner:  owner@example.test    Staff:  staff@example.test
  Password of both:  CHANGE_ME_E2E_PASSWORD
  Stop with Ctrl+C.

TEXT
exec caddy run --config /etc/caddy/Caddyfile --adapter caddyfile
