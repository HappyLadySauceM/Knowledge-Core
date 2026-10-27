# 运行态镜像：standalone 与生产依赖由 CI 在 runner 内准备，这里只打包。
FROM node:24-alpine
WORKDIR /app
ENV NODE_ENV=production PORT=3000 HOSTNAME=0.0.0.0
COPY .next/standalone ./
COPY .runtime/node_modules ./node_modules
COPY .next/static ./.next/static
COPY public ./public
EXPOSE 3000
CMD ["node", "server.js"]
