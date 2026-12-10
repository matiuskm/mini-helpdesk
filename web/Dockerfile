# syntax=docker/dockerfile:1
# Node 26.15.0 LTS (dipin). Output standalone, non-root.
FROM node:26.15.0-alpine AS build
WORKDIR /src
ENV NEXT_TELEMETRY_DISABLED=1
COPY package.json package-lock.json ./
RUN npm ci --ignore-scripts --no-fund
COPY . .
RUN npm run build && node scripts/scan-bundle.mjs

FROM node:26.15.0-alpine AS run
# npm/npx/corepack tidak dibutuhkan saat runtime; membuangnya menghilangkan dependensi bawaan npm (mis. tar) dari permukaan serangan.
RUN rm -rf /usr/local/lib/node_modules /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack \
 && addgroup -S -g 10001 web && adduser -S -G web -u 10001 -s /sbin/nologin web \
 && mkdir -p /app/.next/cache && chown -R web:web /app
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=3000
COPY --from=build --chown=web:web /src/.next/standalone ./
COPY --from=build --chown=web:web /src/.next/static ./.next/static
COPY --from=build --chown=web:web /src/public ./public
USER web
EXPOSE 3000
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=5 \
  CMD wget -qO- http://127.0.0.1:3000/id >/dev/null || exit 1
CMD ["node", "server.js"]
