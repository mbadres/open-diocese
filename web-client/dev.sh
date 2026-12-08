#!/usr/bin/env bash
# Development mode with live reload, the counterpart of `npm run dev`.
#
#   ./dev.sh   then open http://localhost:7331 (the templ proxy, not :8081)
#
# Watches and rebuilds on save:
#   - .templ / .go  -> templ regenerates, the server is rebuilt and restarted
#   - Tailwind      -> output.css is rebuilt when classes or globals.css change
#   - shadcn-templ  -> the JS bundle is rebuilt when component scripts change
# The browser reloads automatically after each change. Ctrl+C stops everything.
# The API server is not started here; run it separately (e.g. the "Server" launch config).
# For breakpoints use the "Web-Client" launch config instead.
set -euo pipefail
cd "$(dirname "$0")"

# Load .env like the VS Code launch configs do (optional). Variables already set in
# the shell win, so `PORT=9000 ./dev.sh` works.
# Supports KEY=value lines with optional surrounding quotes; # lines are comments.
if [[ -f .env ]]; then
	while IFS= read -r line || [[ -n "$line" ]]; do
		[[ "$line" =~ ^[[:space:]]*([A-Za-z_][A-Za-z0-9_]*)=(.*)$ ]] || continue
		key="${BASH_REMATCH[1]}"
		value="${BASH_REMATCH[2]}"
		[[ -n "${!key+set}" ]] && continue
		if [[ "$value" =~ ^\"(.*)\"$ || "$value" =~ ^\'(.*)\'$ ]]; then
			value="${BASH_REMATCH[1]}"
		fi
		export "$key=$value"
	done <.env
fi
port="${PORT:-8081}"
proxy_port=7331 # templ's default proxy port

# Fail fast if a port is taken (e.g. by the "Web-Client" launch config or another
# dev.sh); otherwise the watchers would start and the proxy would silently be missing.
for p in "$port" "$proxy_port"; do
	if (exec 3<>"/dev/tcp/127.0.0.1/$p") 2>/dev/null; then
		echo "dev.sh: port $p is already in use. Stop the other web-client or dev.sh first." >&2
		exit 1
	fi
done

# Serve CSS/JS from disk so watcher output shows up without a rebuild (see assets.UseDir).
export ASSETS_DIRECTORY=assets

# Generate everything once, so the first start is complete.
go generate ./...

# Stop all watchers when this script ends.
trap 'kill $(jobs -p) 2>/dev/null' EXIT
trap 'exit 130' INT TERM HUP

# --watch=always: keep running although stdin is not a terminal in the background.
tailwindcss -i ./assets/css/globals.css -o ./assets/css/output.css --watch=always &
go tool shadcn-templ bundle --watch &

# The server binary is built into bin/ (git-ignored) and started with exec, so templ
# stops the server itself on restart and the port is free again.
go tool templ generate --watch \
	--watch-pattern='(.+\.go$)|(.+\.templ$)|(.+_templ\.txt$)|(assets/css/output\.css$)|(assets/js/.+\.js$)|(assets/static/.+$)' \
	--cmd="go build -o bin/web-client-dev ./cmd/web-client && exec ./bin/web-client-dev" \
	--proxy="http://localhost:${port}" \
	--open-browser=false &

# Run until the script is stopped (Ctrl+C, closed terminal,
# VS Code stop button); the EXIT trap then stops all watchers.
wait
