#!/usr/bin/env bash
# Wipes the local DB and seeds test users and links through the API.
# Requires: postgres running via docker compose, server running.
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
PASSWORD="password123"

cd "$(dirname "$0")/.."

jar_dir="$(mktemp -d)"
trap 'rm -rf "$jar_dir"' EXIT

post() { # cookie_jar path json
  curl -sS --fail-with-body -o /dev/null -b "$1" -c "$1" \
    -X POST "$BASE_URL$2" -H "Content-Type: application/json" -d "$3"
}

user() { # name
  jar="$jar_dir/$1"
  post "$jar" /auth/signup "{\"email\":\"$1@example.com\",\"password\":\"$PASSWORD\"}"
  post "$jar" /auth/login "{\"email\":\"$1@example.com\",\"password\":\"$PASSWORD\"}"
  echo "user $1@example.com"
}

link() { # url title [slug]
  local body="{\"destinationUrl\":\"$1\",\"title\":\"$2\""
  [ -n "${3:-}" ] && body="$body,\"slug\":\"$3\""
  post "$jar" /links "$body}"
  echo "  link $2"
}

curl -sS -o /dev/null "$BASE_URL" || { echo "server not reachable at $BASE_URL" >&2; exit 1; }

docker compose exec -T postgres psql -q -U root -d url_shortener \
  -c "TRUNCATE users, links, clicks, sessions CASCADE;"
echo "db wiped"

user alice
link https://go.dev/doc/effective_go "Effective Go" go-tips
link https://github.com/gin-gonic/gin "Gin framework"
link https://www.postgresql.org/docs/16/index.html "Postgres 16 docs" pg-docs
link https://news.ycombinator.com "Hacker News"

user bob
link "https://www.youtube.com/watch?v=dQw4w9WgXcQ" "Demo video" bob-video
link https://en.wikipedia.org/wiki/URL_shortening "URL shortening - Wikipedia"
link https://docs.docker.com/compose/ "Docker Compose docs"

user carol
link https://www.figma.com/community "Figma community" carol-design
link https://developer.mozilla.org/en-US/docs/Web/HTTP/Headers/Referer "MDN Referer header"
link https://react.dev/learn "React docs"
link https://tailwindcss.com/docs "Tailwind docs" tw-docs

echo "done, password for all users: $PASSWORD"
