FROM node:20-alpine AS constructor

WORKDIR /app
COPY package.json ./
RUN npm install --no-audit --no-fund
COPY tsconfig.json vite.config.ts index.html ./
COPY src ./src

ARG VITE_API_URL=https://api.34.173.247.9.sslip.io
ARG VITE_KEYCLOAK_URL=https://auth.34.173.247.9.sslip.io
ARG VITE_KEYCLOAK_REALM=ticketera
ARG VITE_KEYCLOAK_CLIENT_ID=ticketera-web
ENV VITE_API_URL=$VITE_API_URL
ENV VITE_KEYCLOAK_URL=$VITE_KEYCLOAK_URL
ENV VITE_KEYCLOAK_REALM=$VITE_KEYCLOAK_REALM
ENV VITE_KEYCLOAK_CLIENT_ID=$VITE_KEYCLOAK_CLIENT_ID

RUN npm run build

FROM nginxinc/nginx-unprivileged:1.27-alpine

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=constructor /app/dist /usr/share/nginx/html

EXPOSE 8080
