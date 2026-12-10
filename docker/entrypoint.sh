#!/bin/sh
set -eu

db_path=${PERAPERA_DB:-/data/perapera.db}
db_dir=$(dirname "$db_path")

# A bind mount hides the /data permissions baked into the image, and new host
# directories are usually created by Docker as root. Only fix the database
# directory and SQLite files, never other content in the mount recursively.
if [ "$(id -u)" = 0 ]; then
    mkdir -p "$db_dir"
    chown perapera:perapera "$db_dir"
    for file in "$db_path" "$db_path-wal" "$db_path-shm" "$db_path-journal"; do
        if [ -e "$file" ]; then
            chown perapera:perapera "$file"
            chmod 600 "$file"
        fi
    done
    exec su-exec perapera:perapera "$0" "$@"
fi

mkdir -p "$db_dir"
if [ ! -w "$db_dir" ] || [ ! -x "$db_dir" ]; then
    echo "数据库目录不可写: $db_dir。指定容器 user 时，请确保该用户有目录写入和访问权限。" >&2
    exit 1
fi
umask 077
exec "$@"
