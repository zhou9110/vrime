#!/bin/sh
# Optional HTTPS with a self-signed certificate, run by the nginx image's
# entrypoint before nginx starts.
#
# The certificate is for localhost only: a container cannot know the address of
# its host, so browsers on other devices show a certificate warning that has to
# be clicked through ("Advanced" -> "Proceed"). Keep /etc/vrime/certs on a
# volume so the certificate stays the same when the container is re-created;
# otherwise every new container asks for that confirmation again.
#
#   VRIME_HTTPS=off    do not serve HTTPS (for example behind your own proxy)
set -eu

if [ "${VRIME_HTTPS:-on}" = "off" ]; then
  echo "vrime: HTTPS is off (VRIME_HTTPS=off)"
  exit 0
fi

DIR=/etc/vrime/certs
mkdir -p "$DIR"
cd "$DIR"

# (Re)create the certificate when it is missing or has less than 30 days left.
if [ ! -f server.pem ] || [ ! -f server-key.pem ] \
  || ! openssl x509 -in server.pem -noout -checkend $((30 * 86400)) >/dev/null 2>&1; then
  echo "vrime: creating a self-signed certificate"
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes \
    -keyout server-key.pem -out server.pem -days 825 -subj "/O=VRIME/CN=VRIME" \
    -addext "subjectAltName=DNS:localhost,IP:127.0.0.1,IP:::1" 2>/dev/null
fi
chmod 600 server-key.pem

cp /etc/vrime/https.conf /etc/nginx/conf.d/https.conf
echo "vrime: HTTPS is on (port 443, self-signed certificate)"
