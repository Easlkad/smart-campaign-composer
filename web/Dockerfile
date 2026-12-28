FROM node:24-alpine AS source
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .

FROM source AS test
CMD ["sh", "-c", "npm run check && npm test"]

FROM source AS build
RUN npm run build

FROM nginxinc/nginx-unprivileged:1.29-alpine AS web
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist /usr/share/nginx/html
