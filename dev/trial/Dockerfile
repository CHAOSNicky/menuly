# The trial at home (README.md): the built apps, the API, the worker and a local HTTPS
# front in one container. Local only, never deployed.
FROM node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f AS web
WORKDIR /src
COPY . .
RUN corepack enable \
 && pnpm install --frozen-lockfile --filter "@menuly/public-menu..." --filter "@menuly/restaurant-dashboard..." \
 && pnpm --filter @menuly/public-menu --filter @menuly/restaurant-dashboard build

FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS api
WORKDIR /src
COPY services/api .
RUN CGO_ENABLED=0 go build -o /menuly ./cmd/menuly

FROM caddy:2-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0 AS caddy

# The database's image, for psql; no package is downloaded.
FROM postgres:17.12-alpine3.25@sha256:69bacad2d537e24ac7f3e54cf875c3f0c2e8a985a40db3f63d27ab777748cd67
COPY --from=caddy /usr/bin/caddy /usr/local/bin/caddy
COPY --from=api /menuly /usr/local/bin/menuly
COPY --from=web /src/apps/public-menu/dist /srv/public-menu
COPY --from=web /src/apps/restaurant-dashboard/dist /srv/dashboard
COPY dev/trial/Caddyfile /etc/caddy/Caddyfile
COPY dev/trial/start.sh /usr/local/bin/start-trial
ENTRYPOINT []
CMD ["sh", "/usr/local/bin/start-trial"]
