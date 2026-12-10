# The web component of the stack of TestPreviewStack, as in vesper-demo:
# nginx, which passes /api/ to the api component by its name. It runs as a
# non-root user on port 8080, as the restricted profile requires.
FROM nginxinc/nginx-unprivileged:1.27
COPY nginx.conf /etc/nginx/conf.d/default.conf
