#!/usr/bin/env bash
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
evidence=$repo/evidence
work=$(mktemp -d)
bin=$work/bin
base_port=$((20000 + $$ % 20000))

cleanup() {
	jobs -p | xargs -r kill 2>/dev/null || true
	rm -rf "$work"
}
trap cleanup EXIT

step() { printf '\n== %s\n' "$*"; }

fail() {
	printf 'FAILED: %s\n' "$*"
	exit 1
}

snapshot() {
	find . -path ./.git -prune -o -type f -print0 | sort -z | xargs -0 sha256sum
}

expect() {
	local port=$1 path=$2 accept=$3 status=$4 text=$5 answer
	answer=$(curl -sS -H "Accept: $accept" -w '\n%{http_code} %{content_type}' "http://127.0.0.1:$port$path")
	printf '%s [%s]\n%s\n' "$path" "$accept" "$answer"
	[[ $(tail -n 1 <<<"$answer") == "$status "* ]] || fail "$path [$accept] did not answer $status"
	[[ $answer == *"$text"* ]] || fail "$path [$accept] does not contain $text"
}

wait_for() {
	local port=$1 path=$2 text=$3 deadline=$((SECONDS + 60))
	until curl -s -H 'Accept: application/json' "http://127.0.0.1:$port$path" 2>/dev/null | grep -q "$text"; do
		((SECONDS < deadline)) || fail "$path never answered $text"
		sleep 0.2
	done
}

create() {
	step "fibril new $1 --formats $2"
	fibril new "$1" --formats "$2" --fibril-source "$repo"
	if fibril new "$1" --fibril-source "$repo"; then fail "a second fibril new was accepted"; fi
	cd "$1"
	git config user.name verify && git config user.email verify@example.com
}

reject_waasi_stack() {
	local modules
	if grep -rIn --exclude-dir=.git -e waasi-stack -e wastack -e golint-rules .; then fail "the project mentions wastack"; fi
	modules=$(go list -m all) || fail "go list -m all failed"
	if grep -e waasi-stack -e wastack <<<"$modules"; then fail "wastack is in the project's module list"; fi
	if git config --local core.hooksPath; then fail "git hooks were set"; fi
}

check_formats() {
	local port=$1 formats=$2
	for path in '/:fibril d handler home' /health:ok /orders:Index /orders/7:7; do
		[[ $formats != *html* ]] || expect "$port" "${path%:*}" text/html 200 "${path#*:}"
		[[ $formats != *json* ]] || expect "$port" "${path%:*}" application/json 200 "${path#*:}"
		[[ $formats != *xml* ]] || expect "$port" "${path%:*}" application/xml 200 "${path#*:}"
		expect "$port" "${path%:*}" image/png 406 'Not Acceptable'
	done
	[[ $formats == *html* ]] || expect "$port" /health text/html 406 'Not Acceptable'
}

lifecycle() {
	local name=$1 formats=$2 port=$3 before server
	export TMPDIR=$work/tmp-$name
	mkdir -p "$TMPDIR" "$work/$name-parent" && cd "$work/$name-parent"
	create "$name" "$formats"
	if [[ $formats != *html* ]] && grep templ go.mod; then fail "templ was added without html"; fi

	step "fibril lint on the fresh project"
	fibril lint
	reject_waasi_stack

	step "fibril g handler orders index show"
	before=$(snapshot)
	fibril g handler orders index show --dry-run
	[[ $(snapshot) == "$before" ]] || fail "--dry-run changed files"
	fibril g handler orders index show
	make lint
	reject_waasi_stack

	step "routes answer in every format"
	go build -o "$TMPDIR/server" ./cmd/server
	ADDRESS=127.0.0.1:$port "$TMPDIR/server" &
	server=$!
	wait_for "$port" /health 'ok\|406'
	check_formats "$port" "$formats"
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"

	step "fibril routes"
	fibril routes
	fibril routes --json >"$TMPDIR/routes.json"
	for handler in home.GetHome health.GetHealth orders.Index orders.Show logging.LogRequest; do
		grep -q "\"$handler\"" "$TMPDIR/routes.json" || fail "fibril routes misses $handler"
	done

	step "an unrouted action fails lint until its route is added"
	fibril g handler orders archive
	if make lint; then fail "lint accepted an unrouted handler"; fi
	sed -i 's|^}$|\tapp.Post("/orders/:id/archive", router.handlers.Orders.Archive)\n}|' routers/orders/routes.go
	make lint

	step "fibril d handler orders"
	fibril d handler orders --dry-run | tee "$TMPDIR/destroy.txt"
	grep -q 'routers/orders/routes.go  (edited' "$TMPDIR/destroy.txt" || fail "no warning about the edited routes.go"
	fibril d handler orders --force
	[[ $(snapshot) == "$before" ]] || fail "generate then destroy left changes"
	make lint

	step "fibril d handler home"
	fibril d handler home --dry-run | tee "$TMPDIR/destroy.txt"
	if grep -q '(edited' "$TMPDIR/destroy.txt"; then fail "the untouched welcome page is reported as edited"; fi
	fibril d handler home --force
	if grep -rIn --exclude-dir=.git -e handlers/home -e views/home -e routers/home .; then fail "the welcome page left references"; fi
	if fibril routes --json | grep -q '"/"'; then fail "GET / is still routed"; fi
	make lint
	step "$name passed"
}

violations() {
	export TMPDIR=$work/tmp-violations
	mkdir -p "$TMPDIR" "$work/violations-parent" && cd "$work/violations-parent"
	create broken json
	sed -i 's/GetHealth fiber.Handler/&\n\tOrphan fiber.Handler\n\tName *string/' handlers/health/types.go
	sed -i 's/conventions.JSON(.*)),/conventions.JSON("raw"),/; s/data := /_ = /; s/^.*data.Status = .*$//' handlers/health/get_health.go
	printf 'package heartbeat\n\nimport _ "github.com/gofiber/fiber/v3"\n' >pkgs/heartbeat/fiber.go
	printf 'package health\n\nimport "broken/types"\n\nfunc Leak(_ types.Deps) {}\n' >views/health/leak.go
	mkdir routers/empty && printf 'package empty\n' >routers/empty/empty.go
	mkdir services && printf 'package services\n' >services/services.go
	printf 'package health\n\nimport _ "broken/pkgs/heartbeat"\n' >handlers/health/direct.go
	go tool fibrillint ./... 2>&1 | tee "$TMPDIR/lint.txt" && fail "fibrillint accepted a broken project"
	for message in 'Only handlers/, middlewares/' 'must be a fiber.Handler' 'Missing: Orphan, Name' \
		'must be a value, not a pointer' 'HealthHandler.Orphan has no route' 'must not use types.Deps' \
		'<Resource>Router' 'Render JSON from a view' \
		'Code goes under pkgs/.' 'Depend on the interface in types/'; do
		grep -qF "$message" "$TMPDIR/lint.txt" || fail "fibrillint did not report: $message"
	done
	step "violations passed"
}

hot_reload() {
	local port=$1 server
	export TMPDIR=$work/tmp-reload
	mkdir -p "$TMPDIR" "$work/reload-parent" && cd "$work/reload-parent"
	mkdir "$TMPDIR/decoy"
	printf '#!/bin/sh\necho "used the installed fiber instead of the project tool"\nexit 1\n' >"$TMPDIR/decoy/fiber"
	chmod +x "$TMPDIR/decoy/fiber"
	export PATH=$TMPDIR/decoy:$PATH
	create reload html,json
	fibril doctor
	step "fibril server restarts on changes"
	ADDRESS=127.0.0.1:$port fibril server &
	server=$!
	wait_for "$port" /health '"ok"'
	sed -i 's/Status: "ok"/Status: "changed"/' handlers/health/get_health.go
	wait_for "$port" /health '"changed"'
	sed -i 's|<h1>Health</h1>|<h1>Reloaded</h1>|' views/health/html.templ
	local deadline=$((SECONDS + 60))
	until curl -s -H 'Accept: text/html' "http://127.0.0.1:$port/health" | grep -q Reloaded; do
		((SECONDS < deadline)) || fail "the view change was never served"
		sleep 0.2
	done
	kill -TERM "$server"
	wait "$server" || fail "fibril server did not stop cleanly"
	step "hot reload passed"
}

rm -rf "$evidence" && mkdir -p "$evidence" "$bin"
cd "$repo"
go build -o "$bin/" ./cmd/...
export PATH=$bin:$PATH

names=()
pids=()

scenario() {
	local name=$1
	shift
	(
		trap 'jobs -p | xargs -r kill 2>/dev/null || true' EXIT
		"$@"
	) >"$evidence/$name.txt" 2>&1 &
	names+=("$name")
	pids+=($!)
}

scenario unit go test -race ./...
scenario default lifecycle default html,json $((base_port + 1))
scenario api lifecycle api json $((base_port + 2))
scenario full lifecycle full html,json,xml $((base_port + 3))
scenario violations violations
scenario reload hot_reload $((base_port + 4))

report() {
	local index
	for index in "${!names[@]}"; do
		if wait "${pids[$index]}"; then
			echo "ok      ${names[$index]}"
		else
			echo "FAILED  ${names[$index]} (evidence/${names[$index]}.txt)"
			tail -n 25 "$evidence/${names[$index]}.txt"
		fi
	done
}

report >"$evidence/summary.txt"
cat "$evidence/summary.txt"
! grep -q FAILED "$evidence/summary.txt"
