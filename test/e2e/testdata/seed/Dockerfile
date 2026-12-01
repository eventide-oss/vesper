# A seed image, as the CI of an application builds one (ADR-0008): the
# official postgres image with the SQL files it runs on its first start.
FROM postgres:17.2
COPY seed.sql /docker-entrypoint-initdb.d/
