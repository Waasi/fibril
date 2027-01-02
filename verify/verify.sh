#!/usr/bin/env bash
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
evidence=$repo/evidence
work=$(mktemp -d)
memory=$(mktemp -d /dev/shm/fibril-verify-XXXX 2>/dev/null || mktemp -d)
bin=$work/bin
port_blocks=600
ports_per_block=20
patience=300
scenarios_at_once=$(($(nproc 2>/dev/null || sysctl -n hw.ncpu) / 2 + 2))
export GOFLAGS="${GOFLAGS:-} -trimpath"

mongo_container=fibril-verify-$$
s3_container=fibril-verify-s3-$$
s3_image=versity/versitygw@sha256:6c597c8e9f7aa4ea25ebc1c414349949d1b385a08eac84705e1ec2a876bb8158
mongo_options=(--setParameter ttlMonitorSleepSecs=1)

cleanup() {
	docker rm -fv "$mongo_container" "$s3_container" >/dev/null 2>&1 || true
	jobs -p | xargs -r kill 2>/dev/null || true
	[[ -z ${mongo_process:-} ]] || wait "$mongo_process" 2>/dev/null || true
	rm -rf "$work" "$memory"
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

is_taken() {
	(exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null
}

find_ports() {
	local seed=$1 attempt offset
	for ((attempt = 0; attempt < port_blocks; attempt++)); do
		base_port=$((20000 + (seed + attempt) % port_blocks * ports_per_block))
		for ((offset = 1; offset < ports_per_block; offset++)); do
			if is_taken $((base_port + offset)); then continue 2; fi
		done
		return 0
	done
	fail "found no $((ports_per_block - 1)) free ports in a row between 20000 and 32000"
}

fail_server() {
	local output=$1
	[[ -z $output ]] || tail -n 50 "$output"
	fail "$2"
}

expect_server_running() {
	local output=$1
	kill -0 "$server" 2>/dev/null && ! grep -qs 'address already in use' "$output" && return 0
	fail_server "$output" "the server stopped before it answered"
}

wait_for() {
	local port=$1 path=$2 text=$3 output=${4:-} deadline=$((SECONDS + patience))
	until curl -s -m 10 -H 'Accept: application/json' "http://127.0.0.1:$port$path" 2>/dev/null | grep -q "$text"; do
		expect_server_running "$output"
		((SECONDS < deadline)) || fail_server "$output" "$path never answered $text"
		sleep 0.2
	done
	expect_server_running "$output"
}

wait_for_file() {
	local deadline=$((SECONDS + patience))
	until [[ -e $1 ]]; do
		((SECONDS < deadline)) || fail "$1 never appeared"
		sleep 0.2
	done
}

wait_for_text() {
	local file=$1 text=$2 deadline=$((SECONDS + patience))
	until grep -qF "$text" "$file"; do
		((SECONDS < deadline)) || fail "$file never contained $text"
		sleep 0.2
	done
}

write_missing_tests() {
	if make lint >"$TMPDIR/untested.txt" 2>&1; then fail "lint accepted handlers without tests"; fi
	sed -n 's/.*Run \(fibril g handler [a-z_ ]*\) to generate.*/\1/p' "$TMPDIR/untested.txt" | sort -u | tee "$TMPDIR/commands.txt"
	[[ $(wc -l <"$TMPDIR/commands.txt") == "$1" ]] || fail "lint did not print $1 commands"
	bash -e "$TMPDIR/commands.txt"
	make lint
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

instruct_agents() {
	local before
	step "coding agents get instructions, in new and in older projects"
	grep -q '^# Working in this repo$' AGENTS.md || fail "AGENTS.md has no instructions"
	[[ $(cat CLAUDE.md) == @AGENTS.md ]] || fail "CLAUDE.md does not import AGENTS.md"
	cmp .agents/skills/fibril/SKILL.md .claude/skills/fibril/SKILL.md || fail "the copies of the skill differ"
	(
		cp -r . "$TMPDIR/older"
		cd "$TMPDIR/older"
		before=$(snapshot)
		cp "$repo/pkgs/generator/scaffold/testdata/v0.6.0/plain.golden" CLAUDE.md
		rm AGENTS.md
		rm -r .agents
		sed -i '/AGENTS.md"\|skills/d' fibril.lock.json
		fibril g handler orders index
		fibril d handler orders --force
		[[ $(snapshot | grep -v fibril.lock.json) == "$(grep -v fibril.lock.json <<<"$before")" ]] || fail "an older project does not end up like a new one"
		echo '- Use tabs.' >>.agents/skills/fibril/SKILL.md
		fibril g handler orders index | tee "$TMPDIR/skill.txt"
		grep -q 'its copy\|differ' "$TMPDIR/skill.txt" || fail "nothing says that one copy of the skill was edited"
	)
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
	instruct_agents

	step "fibril g handler orders index show"
	before=$(snapshot)
	fibril g handler orders index show --dry-run
	[[ $(snapshot) == "$before" ]] || fail "--dry-run changed files"
	fibril g handler orders index show
	make lint
	reject_waasi_stack

	step "the generated tests pass and catch a broken handler"
	make verify
	sed -i 's/return conventions.Render(ctx,/return ctx.SendString("broken")\n\t\t&/' handlers/orders/show.go
	if go test ./handlers/orders; then fail "the generated tests accept a broken handler"; fi
	fibril g handler orders show --force
	make verify

	step "the commands that lint prints write tests that pass"
	(
		cp -r . "$TMPDIR/untested"
		cd "$TMPDIR/untested"
		rm handlers/home/get_home_test.go handlers/health/get_health_test.go
		write_missing_tests 2
		make verify
		if grep -rn 't.Skip' handlers; then fail "unedited handlers got skipped tests"; fi
		step "actions with their own names and files get tests that fit"
		fibril g handler report export_csv login raw --formats json
		mv handlers/report/login.go handlers/report/session.go
		sed -i 's/ExportCsv/ExportCSV/g; s/exportCsv/exportCSV/g' handlers/report/*.go routers/report/*.go views/report/*.go
		sed -i 's|"/reports/:id/raw", |"/raw", conventions.Public, |' routers/report/routes.go
		perl -0pi -e 's/\t\tdata := .*?\n\t\t\)\n/\t\treturn ctx.SendString("raw")\n/s; s/\t"[^"]*(conventions|views[^"]*)"\n//g; s/\tviews "[^"]*"\n//' handlers/report/raw.go
		rm handlers/report/*_test.go
		write_missing_tests 1
		[[ ! -e handlers/report/login.go ]] || fail "a handler in another file was generated again"
		grep -q 'write a test for ExportCSV' handlers/report/export_csv_test.go || fail "the answer of an edited handler was guessed"
		make verify
	)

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
	fibril g handler orders archive --skip-tests
	[[ ! -e handlers/orders/archive_test.go ]] || fail "--skip-tests wrote a test"
	make lint 2>&1 | tee "$TMPDIR/lint.txt" && fail "lint accepted an unrouted handler without a test"
	grep -q 'OrdersHandler.Archive has no route' "$TMPDIR/lint.txt" || fail "nothing says that the handler has no route"
	grep -q 'OrdersHandler has no test for Archive. Run fibril g handler orders archive' "$TMPDIR/lint.txt" || fail "nothing says that the handler has no test"
	fibril g handler orders archive | tee "$TMPDIR/test.txt"
	grep -q '^1 created, 0 updated' "$TMPDIR/test.txt" || fail "adding the missing test changed something else"
	sed -i 's|^}$|\tapp.Post("/orders/:id/archive", router.handlers.Orders.Archive)\n}|' routers/orders/routes.go
	make lint
	make verify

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
	mkdir -p pkgs/models/notes && printf 'package notes\n\nimport _ "database/sql"\n' >pkgs/models/notes/types.go
	sed -i 's|^\tapp.Get(.*|&\n\tapp.Get("/open", router.handlers.Health.GetHealth)|' routers/health/routes.go
	go tool fibrillint ./... 2>&1 | tee "$TMPDIR/lint.txt" && fail "fibrillint accepted a broken project"
	for message in 'Only handlers/, middlewares/' 'must be a fiber.Handler' 'Missing: Orphan, Name' \
		'must be a value, not a pointer' 'HealthHandler.Orphan has no route' 'HealthHandler has no test for Orphan, Name' 'must not use types.Deps' \
		'<Resource>Router' 'Render JSON from a view' \
		'Code goes under pkgs/.' 'Depend on the interface in types/' \
		'Models are plain data' "This route doesn't say who may use it"; do
		grep -qF "$message" "$TMPDIR/lint.txt" || fail "fibrillint did not report: $message"
	done
	step "violations passed"
}

mongo_failed() {
	local reason
	reason=$(grep -o '"errmsg":"[^"]*"' "$evidence/mongod.txt" | tail -n 1 || true)
	fail "MongoDB did not start on port $1: ${reason:-$(tail -n 5 "$evidence/mongod.txt" | tr '\n' ' ')}"
}

start_mongo() {
	local port=$1 mongod=${FIBRIL_TEST_MONGOD:-mongod} deadline mongo_data
	[[ -z ${FIBRIL_TEST_MONGO_URI:-} ]] || return 0
	if command -v "$mongod" >/dev/null; then
		mongo_data=$(mktemp -d "$memory/mongo-XXXX")
		"$mongod" --dbpath "$mongo_data" --port "$port" --bind_ip 127.0.0.1 "${mongo_options[@]}" >"$evidence/mongod.txt" 2>&1 &
		mongo_process=$!
		is_ready() { grep -qi 'waiting for connections' "$evidence/mongod.txt"; }
		is_running() { kill -0 "$mongo_process" 2>/dev/null; }
	elif command -v docker >/dev/null; then
		docker run -d --name "$mongo_container" --tmpfs /data/db -p "127.0.0.1:$port:27017" mongo:8.0 "${mongo_options[@]}" >"$evidence/mongod.txt" 2>&1 || mongo_failed "$port"
		is_ready() { docker exec "$mongo_container" mongosh --quiet --eval 'db.runCommand({ping: 1})' >/dev/null 2>&1; }
		is_running() {
			local state
			state=$(docker inspect -f '{{.State.Running}}' "$mongo_container" 2>/dev/null || true)
			docker logs "$mongo_container" >"$evidence/mongod.txt" 2>&1
			[[ $state == true ]]
		}
	else
		return 1
	fi
	deadline=$((SECONDS + patience))
	until is_ready; do
		is_running && ((SECONDS < deadline)) || mongo_failed "$port"
		sleep 0.2
	done
	export FIBRIL_TEST_MONGO_URI=mongodb://127.0.0.1:$port
}

expect_mongo_failure() {
	local port=$1 reason=$2 folder
	folder=$(mktemp -d "$TMPDIR/mongo-XXXX")
	if (
		unset FIBRIL_TEST_MONGO_URI
		work=$folder evidence=$folder mongo_container=$mongo_container-broken
		start_mongo "$port"
	) >"$folder/output.txt" 2>&1; then fail "a MongoDB that cannot start counts as started"; fi
	docker rm -fv "$mongo_container-broken" >/dev/null 2>&1 || true
	cat "$folder/output.txt"
	grep "FAILED: MongoDB did not start on port $port: " "$folder/output.txt" | grep -qi "$reason" || fail "the reason why MongoDB did not start is missing: $reason"
}

expect_mongo_failures() {
	local taken=$1 free=$2
	expect_mongo_failure "$taken" 'in use\|already allocated'
	local mongo_options=(--no-such-option)
	expect_mongo_failure "$free" 'unrecogni[sz]ed option'
}

expect_server_failure() {
	local port=$1 reason=$2 output=$3
	echo "$output" >"$TMPDIR/server.txt"
	if (wait_for "$port" /health '"ok"' "$TMPDIR/server.txt") >"$TMPDIR/failed.txt" 2>&1; then fail "a server that does not answer counts as started"; fi
	cat "$TMPDIR/failed.txt"
	grep -qF "$output" "$TMPDIR/failed.txt" || fail "the server's output is missing"
	grep -q "FAILED: $reason" "$TMPDIR/failed.txt" || fail "the reason is missing: $reason"
}

taken_ports() {
	local port block server patience=10
	export TMPDIR=$work/tmp-ports
	mkdir -p "$TMPDIR/listener"
	step "ports that another program uses"
	find_ports $(($$ + port_blocks / 2))
	block=$base_port port=$((base_port + 7))
	printf 'package main\n\nimport (\n\t"net"\n\t"os"\n)\n\nfunc main() {\n\tlistener, err := net.Listen("tcp", os.Args[1])\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\tfor {\n\t\tif _, err := listener.Accept(); err != nil {\n\t\t\tpanic(err)\n\t\t}\n\t}\n}\n' >"$TMPDIR/listener/main.go"
	go build -o "$TMPDIR/listen" "$TMPDIR/listener/main.go"
	"$TMPDIR/listen" "127.0.0.1:$port" &
	until is_taken "$port"; do sleep 0.2; done
	find_ports $(($$ + port_blocks / 2))
	((base_port != block)) || fail "a block with a taken port was chosen"
	if command -v "${FIBRIL_TEST_MONGOD:-mongod}" >/dev/null; then expect_mongo_failures "$port" $((port + 1)); fi
	if docker image inspect mongo:8.0 >/dev/null 2>&1; then
		FIBRIL_TEST_MONGOD=no-such-mongod expect_mongo_failures "$port" $((port + 1))
	fi
	false &
	server=$!
	expect_server_failure "$port" 'the server stopped before it answered' 'panic: no settings'
	sleep 60 &
	server=$!
	expect_server_failure "$port" 'the server stopped before it answered' 'listen tcp4: bind: address already in use'
	patience=1 expect_server_failure "$port" '/health never answered "ok"' 'Failed to compile'
	step "taken ports passed"
}

submit() {
	local port=$1 path=$2 status=$3 text=$4 answer
	shift 4
	answer=$(curl -sS -H 'Accept: text/html' -w '\n%{http_code} %{redirect_url}' "$@" "http://127.0.0.1:$port$path")
	printf 'POST %s\n%s\n' "$path" "$answer"
	[[ $(tail -n 1 <<<"$answer") == "$status "* ]] || fail "POST $path did not answer $status"
	[[ $answer == *"$text"* ]] || fail "POST $path does not contain $text"
	response=$answer
	location=$(tail -n 1 <<<"$answer")
	location=${location#* }
	location=${location#http://127.0.0.1:$port}
}

create_with_mongo() {
	export TMPDIR=$work/tmp-$1 MONGO_URI=$FIBRIL_TEST_MONGO_URI MONGO_DB=fibril_verify_$1_$$
	mkdir -p "$TMPDIR" "$work/$1-parent" && cd "$work/$1-parent"
	step "fibril new $1 --db mongo --formats $2"
	fibril new "$1" --db mongo --formats "$2" --fibril-source "$repo" | tee "$TMPDIR/new.txt"
	if grep -qi docker "$TMPDIR/new.txt" "$1/README.md" "$1/AGENTS.md" "$1/.agents/skills/fibril/SKILL.md" || [[ -e $1/compose.yaml ]]; then fail "the project assumes Docker"; fi
	cd "$1"
	git config user.name verify && git config user.email verify@example.com
	git check-ignore .env || fail ".env is not ignored"
	grep -q '^MONGO_DB=' .env.example || fail ".env.example has no database name"
	reject_waasi_stack
	make lint
}

drop_database() {
	mkdir cmd/drop
	printf 'package main\n\nimport (\n\t"context"\n\t"log"\n\n\t"github.com/waasi/fibril/pkgs/data/mongo"\n)\n\nfunc main() {\n\tdatabase, err := mongo.Connect(context.Background())\n\tif err != nil {\n\t\tlog.Fatal(err)\n\t}\n\tif err := database.Drop(context.Background()); err != nil {\n\t\tlog.Fatal(err)\n\t}\n}\n' >cmd/drop/main.go
	go run ./cmd/drop
	rm -r cmd/drop
}

sign_in_data() {
	mkdir cmd/signindata
	cat >cmd/signindata/main.go <<-'EOF'
		package main

		import (
			"context"
			"fmt"
			"log"

			"github.com/waasi/fibril/pkgs/data/mongo"
			"go.mongodb.org/mongo-driver/v2/bson"
		)

		func main() {
			ctx := context.Background()
			database, err := mongo.Connect(ctx)
			if err != nil {
				log.Fatal(err)
			}
			for _, name := range []string{"users", "passwords", "password_resets", "sessions"} {
				var found []bson.M
				cursor, err := database.Collection(name).Find(ctx, bson.D{})
				if err != nil {
					log.Fatal(err)
				}
				if err := cursor.All(ctx, &found); err != nil {
					log.Fatal(err)
				}
				fmt.Println(name, len(found))
				for _, document := range found {
					fmt.Println(name, document["email"], document["_id"], document["userId"], document["hash"])
				}
			}
		}
	EOF
	go run ./cmd/signindata >"$TMPDIR/signindata.txt"
	rm -r cmd/signindata
	cat "$TMPDIR/signindata.txt"
}

mongo_pages() {
	local port=$1 server before migration mixed
	create_with_mongo shop html,json
	before=$(snapshot)

	step "models, a custom finder and migrations"
	fibril g model stock_item name:string! 'price:decimal?' --dry-run
	[[ $(snapshot) == "$before" ]] || fail "--dry-run changed files"
	fibril g model stock_item name:string! 'price:decimal?'
	printf 'package stockitems\n\nimport (\n\t"context"\n\n\t"github.com/waasi/fibril/pkgs/data"\n)\n\ntype Store interface {\n\tdata.Store[StockItem]\n\tFindCheapest(ctx context.Context) (StockItem, error)\n}\n' >pkgs/models/stockitems/store.go
	printf '\nfunc (store StockItemStore) FindCheapest(ctx context.Context) (stockitems.StockItem, error) {\n\treturn store.FindOne(ctx, data.Query{}.SortBy("price"))\n}\n' >>pkgs/mongo/stockitems.go
	sed -i 's|^\t"github.com/waasi/fibril/pkgs/data/mongo"|\t"github.com/waasi/fibril/pkgs/data"\n&|' pkgs/mongo/stockitems.go
	make generate
	grep -q 'StockItems() stockitems.Store' types/models.go || fail "the custom finder is not in Models"
	grep -q 'write a test for FindCheapest' pkgs/mongo/stockitems_find_cheapest_test.go || fail "the custom finder has no test to fill in"
	fibril g migration add_currency
	fibril g migration backfill
	migration=$(ls pkgs/db/migrations/*_backfill.go)
	perl -0pi -e 's/return nil/return context.Canceled/; s/\tDown: func.*?\n\t\},\n//s' "$migration"
	if fibril db:migrate; then fail "a failing migration was accepted"; fi
	fibril db:status | tee "$TMPDIR/status.txt"
	grep -q '^applied .* add_currency' "$TMPDIR/status.txt" && grep -q '^pending .* backfill' "$TMPDIR/status.txt" || fail "wrong status after a failure"
	sed -i 's/context.Canceled/nil/' "$migration"
	fibril db:migrate --dry-run | tee "$TMPDIR/status.txt"
	grep -q '1 would be migrated' "$TMPDIR/status.txt" || fail "--dry-run did not list the migration"
	fibril db:status | grep '^pending .* backfill' || fail "--dry-run migrated"
	fibril db:migrate | tee "$TMPDIR/status.txt"
	grep -q '^1 migrated' "$TMPDIR/status.txt" || fail "the failed migration was not retried"
	if fibril db:rollback; then fail "a migration without Down was rolled back"; fi

	step "a model that is kept gets no tests for other fields"
	fibril g model kept name:string! --skip-tests
	mixed=$(snapshot)
	fibril g model kept name:string! total:int | tee "$TMPDIR/kept.txt"
	grep -q 'exists with other fields' "$TMPDIR/kept.txt" || fail "nothing says that the model was kept"
	[[ $(snapshot) == "$mixed" ]] || fail "a kept model got tests"
	fibril g model kept name:string!
	go vet ./... && go test ./pkgs/models/...
	fibril d model kept --force

	step "resources that would mix with other files are refused"
	fibril g resource visit guest:ref
	fibril g resource visit guest:ref | grep '^0 created' || fail "the same resource twice changed files"
	fibril g model guest name:string!
	fibril g handler ticket list_tickets
	mixed=$(snapshot)
	if fibril g resource visit guest:ref; then fail "a select was added to half a resource"; fi
	if fibril g resource ticket title; then fail "a resource was mixed with a handler"; fi
	if fibril d resource guests --force; then fail "a model was destroyed as a resource"; fi
	[[ $(snapshot) == "$mixed" ]] || fail "a refused command changed files"
	fibril d model guest --dry-run | tee "$TMPDIR/users.txt"
	grep -q "stop compiling" "$TMPDIR/users.txt" && fail "a model nobody uses has a warning"
	fibril g resource visit guest:ref --force
	fibril d model guest --dry-run | grep "handlers/visit/references.go" || fail "no warning about the resource that uses a model"
	fibril g resource option name:string! guest:ref
	fibril g resource api_url name:string! guest:ref
	fibril g resource router name:string!
	fibril g resource slice name:string!
	make lint
	go test ./handlers/... ./views/... ./pkgs/models/...
	fibril d resource router --force
	fibril d resource slice --force
	step "--force leaves nothing stale behind"
	fibril g resource visit name:string! --force | tee "$TMPDIR/force.txt"
	grep -q 'delete  handlers/visit/references.go' "$TMPDIR/force.txt" || fail "a stale file was kept"
	make lint
	fibril g resource visit guest:ref --force
	printf '\nfunc extra() {}\n' >>handlers/visit/references.go
	mixed=$(snapshot)
	if fibril g resource visit name:string! --force; then fail "an edited file was deleted"; fi
	[[ $(snapshot) == "$mixed" ]] || fail "a refused --force changed files"
	fibril g resource visit guest:ref --force
	fibril d resource option --force
	fibril d resource api_url --force
	fibril d model guest --force
	fibril g resource visit guest:ref --force
	make lint
	fibril d resource visits --force
	fibril d handler ticket --force

	step "a resource with every field type"
	fibril g resource trip 'delivery:{city:string,geo:{lat:float}}' 'stop:{city:string,note:string}?' 'answers:[]{note:string?,agreed:bool?}'
	fibril g resource demand text:text! count:int! rate:float! price:decimal! agreed:bool! at:time! key:id! extra:map! raw:any! owner:ref! \
		'tags:[]string!' 'flags:[]bool!' 'owners:[]ref!' 'address:{street:string?,geo:{lat:float}!}!' 'rows:[]{name:string!}!'
	fibril g resource company name:string! 'company:ref?' | tee "$TMPDIR/self.txt"
	if grep -q 'no Company model yet' "$TMPDIR/self.txt"; then fail "a model cannot refer to itself"; fi
	fibril g resource invoice title:string! 'notes:text?' total:int! small:int32 rate:float price:decimal paid:bool 'approved:bool?' \
		issued_at:time! 'due_at:time?' token:id extra:map payload:any company:ref! 'tags:[]string' 'scores:[]int' 'buyers:[]ref' \
		'address:{street:string!,zip:string?}' 'billing:{name:string!}?' 'lines:[]{company:ref,qty:int!,options:[]{name:string!}}'
	make lint
	fibril db:migrate
	fibril doctor
	if MONGO_URI=mongodb://ada:secret@127.0.0.1:1 fibril doctor >"$TMPDIR/doctor.txt" 2>&1; then fail "doctor accepts a MongoDB that does not answer"; fi
	grep -q 'at 127.0.0.1:1' "$TMPDIR/doctor.txt" && grep -q 'fix: set MONGO_URI' "$TMPDIR/doctor.txt" || fail "doctor does not explain how to reach MongoDB"
	if grep -q 'secret\|docker' "$TMPDIR/doctor.txt"; then fail "doctor shows the password or assumes Docker"; fi
	go build -o "$TMPDIR/server" ./cmd/server
	ADDRESS=127.0.0.1:$port "$TMPDIR/server" &
	server=$!
	wait_for "$port" /health '"ok"'

	step "create, fix, edit and delete through the forms"
	expect "$port" /invoices text/html 200 'No invoices yet'
	submit "$port" /companies 303 /companies/ -d name=Acme
	local company=${location##*/} invoice
	local valid=(-d title=March -d total=3 -d price=19.90 -d issuedAt=2026-03-04T05:06 -d "companyId=$company" -d address.street=Main -d tags= -d tags=red -d 'lines[4].qty=2' -d 'lines[4].options[1].name=big')
	expect "$port" /invoices/new text/html 200 '>Acme</option>'
	submit "$port" /invoices 422 'Title is required.' "${valid[@]}" -d title= -d 'extra={'
	[[ $(curl -sS "http://127.0.0.1:$port/invoices" -H 'Accept: application/json') == *'"total":0'* ]] || fail "an invalid invoice was saved"
	submit "$port" /invoices 303 /invoices/ "${valid[@]}"
	invoice=$location
	expect "$port" "$invoice" text/html 200 19.90
	expect "$port" "$invoice" application/json 200 '"options":[{"name":"big"}]'
	expect "$port" "$invoice/edit" text/html 200 'value="2026-03-04T05:06"'
	submit "$port" "$invoice" 303 "$invoice" -d title=April
	expect "$port" "$invoice" application/json 200 '"title":"April"'
	expect "$port" "$invoice" application/json 200 '"price":"19.90"'
	submit "$port" "$invoice" 403 'another site' -d title=Stolen -H 'Origin: https://evil.test'
	submit "$port" "$invoice" 422 'id="companyId-error">Error: Company: &#34;nope&#34; is not a valid ID.' -d companyId=nope
	submit "$port" /trips 303 /trips/ -d delivery.city=Cusco -d delivery.geo.lat=1.5 -d stop.city=Lima -d stop.note=Late
	local trip=$location
	submit "$port" "$trip" 303 "$trip" -d delivery.geo.lat=2.5 -d stop.note=
	expect "$port" "$trip" application/json 200 '"delivery":{"city":"Cusco","geo":{"lat":2.5}},"stop":{"city":"Lima","note":""}'
	submit "$port" "$trip" 303 "$trip" -d answers= -d 'answers[0].note=' -d 'answers[0].agreed=false' -d 'answers[1].note=' -d 'answers[1].agreed='
	expect "$port" "$trip" application/json 200 '"answers":[{"note":null,"agreed":false}]'
	submit "$port" "$invoice/delete" 303 /invoices -X POST
	expect "$port" "$invoice" text/html 404 'Page not found'
	expect "$port" "$invoice" application/json 404 '"status":404'

	step "every error links to its field"
	submit "$port" /demands 422 '15 problems to fix' -d text=
	local target
	for target in $(grep -o 'href="#[^"]*"' <<<"$response" | cut -d'"' -f2); do
		[[ $response == *"id=\"${target#\#}\""* && $response == *"id=\"${target#\#}-error\""* ]] || fail "$target has no field with an error"
	done
	[[ $(grep -o '(required)' <<<"$response" | wc -l) -ge 15 ]] || fail "a required field is not marked"

	step "crafted names and wrong types"
	submit "$port" /invoices 422 'Title is required.' -d 'lines[9999999999].qty=1' -d 'lines[+999999999].qty=1' -d title= --max-time 30

	step "pages of 30 records"
	for number in $(seq 30); do
		submit "$port" /invoices 303 /invoices/ "${valid[@]}" -d "title=Invoice $number" >/dev/null
	done
	expect "$port" /invoices text/html 200 '1 to 25 of 30'
	expect "$port" '/invoices?page=2' text/html 200 '26 to 30 of 30'
	step "more records than a select lists"
	for number in $(seq 200); do
		printf 'url = "http://127.0.0.1:%s/companies"\ndata = "name=Company %s"\noutput = /dev/null\n' "$port" "$number"
	done >"$TMPDIR/companies.txt"
	curl -sS --parallel --config "$TMPDIR/companies.txt"
	expect "$port" /invoices/new text/html 200 'enter the ID of another'
	step "a form at the limit stays small, one over it is refused"
	{ printf 'title='; for number in $(seq 0 999); do printf '&lines[%d].companyId=%s' "$number" "$company"; done; } >"$TMPDIR/full.txt"
	submit "$port" /invoices 422 'Title is required.' --data-binary "@$TMPDIR/full.txt" --max-time 30 >"$TMPDIR/full.html"
	printf '1000 rows render %s bytes, the server peaked at %s\n' "$(wc -c <"$TMPDIR/full.html")" "$(grep VmHWM "/proc/$server/status" 2>/dev/null || true)"
	(($(wc -c <"$TMPDIR/full.html") < 100000000)) || fail "a form at the limit is too big"
	printf '&lines[1000].qty=1' >>"$TMPDIR/full.txt"
	submit "$port" /invoices 400 'more than 1000 rows and list values' --data-binary "@$TMPDIR/full.txt"
	submit "$port" /companies 303 /companies/ -d name=Zebra
	local last=${location##*/}
	submit "$port" /invoices 303 /invoices/ "${valid[@]}"
	invoice=$location
	expect "$port" "$invoice/edit" text/html 200 'Current: Acme'
	submit "$port" "$invoice" 303 "$invoice" -d "companyId=$last"
	expect "$port" "$invoice/edit" text/html 200 'Current: Zebra'
	submit "$port" "$invoice" 422 'not a valid ID' -d companyId=nope
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"

	step "make verify in the project"
	make verify
	printf '\nfunc TestExtra(_ *testing.T) {}\n' >>handlers/trip/get_trip_test.go
	mixed=$(snapshot)
	fibril g resource trip 'delivery:{city:string,geo:{lat:float}}' 'stop:{city:string,note:string}?' 'answers:[]{note:string?,agreed:bool?}' --force --skip-tests
	[[ $(snapshot) == "$mixed" ]] || fail "--skip-tests changed existing tests"
	rm handlers/trip/*_test.go
	write_missing_tests 1
	make verify
	(
		unset FIBRIL_TEST_MONGO_URI
		export MONGO_URI=mongodb://127.0.0.1:1
		step "generated tests need no database, and those of the stores are skipped"
		go test -count=1 -v ./... | grep -e '^--- ' -e '^ok' -e FAIL | tee "$TMPDIR/tests.txt"
	)
	grep -q '^--- PASS: TestCreateInvoice ' "$TMPDIR/tests.txt" && grep -q '^--- SKIP: TestInvoiceStore' "$TMPDIR/tests.txt" || fail "the generated tests did not run as expected"
	if grep -rn -e CheckAccept -e renderMissing -e 'errors\.Is' handlers; then fail "handlers repeat what the central error handler does"; fi
	if FIBRIL_TEST_MONGO_URI=mongodb://127.0.0.1:1 make verify; then fail "make verify passed without a database"; fi

	drop_database
	step "destroying everything leaves no trace"
	fibril d resource invoice --force
	fibril d resource company --force
	fibril d resource demand --force
	fibril d resource trip --force
	fibril d model stock_item --force
	rm pkgs/db/migrations/[0-9]*.go
	make generate
	[[ $(snapshot) == "$before" ]] || fail "generate then destroy left changes"
	step "mongo pages passed"
}

mongo_api() {
	local port=$1 server answer
	create_with_mongo shopapi json
	if grep -rl templ go.mod views; then fail "templ was added without html"; fi
	fibril g resource order title:string! 'parent:ref?' 'lines:[]{qty:int!}!' | tee "$TMPDIR/generate.txt"
	grep -q 'no Parent model yet' "$TMPDIR/generate.txt" || fail "no hint about the missing model"
	make lint
	go build -o "$TMPDIR/server" ./cmd/server
	ADDRESS=127.0.0.1:$port "$TMPDIR/server" &
	server=$!
	wait_for "$port" /health '"ok"'
	local json=(-H 'Accept: application/json' -H 'Content-Type: application/json')
	submit "$port" /orders 422 '"title":"Title is required."' "${json[@]}" -d '{"lines":[{"qty":1}]}'
	submit "$port" /orders 422 '"lines":"Lines has the wrong type."' "${json[@]}" -d '{"title":"One","lines":"none"}'
	[[ $response != *'Title is required'* ]] || fail "a field that was sent is reported as missing"
	submit "$port" /orders 201 '"title":"One"' "${json[@]}" -d '{"title":"One","lines":[{"qty":1}]}'
	submit "$port" /orders 422 '"lines":"Lines is required."' "${json[@]}" -d '{"title":"One","lines":[]}'
	submit "$port" /orders 406 'Not Acceptable' -H 'Accept: application/xml' -H 'Content-Type: application/json' -d '{"title":"Lost","lines":[{"qty":1}]}'
	expect "$port" /orders application/json 200 '"total":1,'
	answer=$(curl -sS "http://127.0.0.1:$port/orders" "${json[@]}" | sed 's/.*"id":"\([0-9a-f]*\)".*/\1/')
	submit "$port" "/orders/$answer" 200 '"qty":1' "${json[@]}" -X PUT -d '{"title":"Two"}'
	submit "$port" "/orders/$answer" 204 '' "${json[@]}" -X DELETE
	submit "$port" "/orders/$answer" 404 '"status":404' "${json[@]}" -X DELETE
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
	drop_database

	step "pages added to a project that started without them"
	sed -i 's/"json"/"html", "json"/' fibril.json
	local before
	before=$(snapshot)
	if fibril g resource note title:string! 2>"$TMPDIR/templ.txt"; then fail "pages were generated without templ"; fi
	[[ $(snapshot) == "$before" ]] || fail "a refused command changed files"
	grep '^  go get -tool' "$TMPDIR/templ.txt" | bash
	if fibril g resource note title:string! 2>"$TMPDIR/templ.txt"; then fail "nothing says that the pages were not compiled"; fi
	grep '^  //go:generate' "$TMPDIR/templ.txt" | sed 's/^  //' >>cmd/server/generate.go
	make generate
	make lint
	go build ./...
	make verify
	grep -q 'errorpages.ShowHTML' routers/app.go || fail "the error pages were not added with html"
	drop_database
	step "mongo api passed"
}

mongo_html() {
	create_with_mongo shophtml html
	local before
	before=$(snapshot)
	fibril g resource company name:string!
	fibril g resource order title:string! 'note:text?' total:int! company:ref 'lines:[]{qty:int!}'
	fibril g model bill title:string! total:int! --skip-tests
	fibril g resource bill title:string! --skip-model | tee "$TMPDIR/partial.txt"
	grep -q 'got no tests' "$TMPDIR/partial.txt" || fail "nothing says that partial pages have no tests"
	write_missing_tests 1
	make verify
	fibril d resource bill --force
	fibril d resource order --force
	fibril d resource company --force
	[[ $(snapshot) == "$before" ]] || fail "generate then destroy left changes"
	mv routers/app.go routers/server.go
	mv types/typestest/deps.go types/typestest/fakes.go
	mv views/errorpages/html.templ views/errorpages/pages.templ
	mv views/errorpages/types.go views/errorpages/shapes.go
	rm views/errorpages/*_templ.go
	sed -i 's/"html"/"html", "json", "xml"/' fibril.json
	fibril g handler report summary
	[[ ! -e routers/app.go && ! -e types/typestest/deps.go && ! -e views/errorpages/html.templ ]] || fail "shared files that were moved are written again"
	grep -q 'errorpages.ShowXML(data)' routers/server.go || fail "a moved app got no error page for the new format"
	make verify
	step "mongo html passed"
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
	ADDRESS=127.0.0.1:$port fibril server >"$TMPDIR/server.txt" 2>&1 &
	server=$!
	wait_for "$port" /health '"ok"' "$TMPDIR/server.txt"
	sed -i 's/Status: "ok"/Status: "changed"/' handlers/health/get_health.go
	wait_for "$port" /health '"changed"' "$TMPDIR/server.txt"
	sed -i 's|<h1>Health</h1>|<h1>Reloaded</h1>|' views/health/html.templ
	local deadline=$((SECONDS + patience))
	until curl -s -m 10 -H 'Accept: text/html' "http://127.0.0.1:$port/health" | grep -q Reloaded; do
		expect_server_running "$TMPDIR/server.txt"
		((SECONDS < deadline)) || fail_server "$TMPDIR/server.txt" "the view change was never served"
		sleep 0.2
	done
	kill -TERM "$server"
	wait "$server" || fail_server "$TMPDIR/server.txt" "fibril server did not stop cleanly"
	cat "$TMPDIR/server.txt"
	step "hot reload passed"
}

mailers() {
	local name=$1 port=$2 before server
	step "fibril g mailer"
	before=$(snapshot)
	fibril g mailer password_reset --dry-run
	[[ $(snapshot) == "$before" ]] || fail "--dry-run changed files"
	fibril g mailer password_reset
	fibril g mailer welcome | tee "$TMPDIR/mailer.txt"
	grep -q '^3 created\|^2 created' "$TMPDIR/mailer.txt" || fail "a second email changed the wiring"
	make lint
	make verify

	step "a handler sends an email to the console"
	sed -i 's/_ types.Deps/deps types.Deps/; s/return func(ctx fiber.Ctx) error {/&\n\t\tif err := mailers.SendWelcome(ctx.Context(), deps.Mailer, "ada@example.com", mailers.Welcome{Name: "Ada", Link: "https:\/\/example.com\/?a=1\&b=2"}); err != nil {\n\t\t\treturn err\n\t\t}/' handlers/home/get_home.go
	sed -i "s|\"$name/types\"|&\n\t\"$name/views/mailers\"|" handlers/home/get_home.go
	make lint
	make verify
	go build -o "$TMPDIR/server" ./cmd/server
	ADDRESS=127.0.0.1:$port "$TMPDIR/server" >"$TMPDIR/emails.txt" 2>&1 &
	server=$!
	wait_for "$port" /health '"ok"' "$TMPDIR/emails.txt"
	expect "$port" / application/json 200 ''
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
	cat "$TMPDIR/emails.txt"
	grep -q 'MAILER is not set' "$TMPDIR/emails.txt" || fail "nothing says that emails are not sent"
	grep -qF 'https://example.com/?a=1&b=2' "$TMPDIR/emails.txt" || fail "the email was not printed"

	step "fibril g mailer --adapter ses"
	fibril g mailer --adapter ses | tee "$TMPDIR/mailer.txt"
	grep -q 'MAIL_FROM=' "$TMPDIR/mailer.txt" || fail "the settings were not printed"
	before=$(snapshot)
	fibril g mailer --adapter ses
	[[ $(snapshot) == "$before" ]] || fail "adding SES twice changed files"
	make lint
	make verify
	go build -o "$TMPDIR/server" ./cmd/server
	refuse_to_start "$port" 'MAILER is "nope"' MAILER=nope
	refuse_to_start "$port" 'not a sender address' MAILER=ses MAIL_FROM=
	refuse_to_start "$port" 'set AWS_REGION' MAILER=ses MAIL_FROM=shop@example.com AWS_REGION= AWS_DEFAULT_REGION= AWS_CONFIG_FILE=/dev/null
	fibril d mailer password_reset --force
	make lint
	make verify
}

refuse_to_start() {
	local port=$1 reason=$2
	shift 2
	if env "$@" ADDRESS="127.0.0.1:$port" timeout 20 "$TMPDIR/server" 2>"$TMPDIR/refused.txt"; then fail "the server started with $*"; fi
	cat "$TMPDIR/refused.txt"
	grep -qF "$reason" "$TMPDIR/refused.txt" || fail "the server did not say why it refused $*"
}

mail_pages() {
	export TMPDIR=$work/tmp-mailpages
	mkdir -p "$TMPDIR" "$work/mailpages-parent" && cd "$work/mailpages-parent"
	create mailpages html,json
	mailers mailpages "$1"
	step "mail pages passed"
}

mail_api() {
	create_with_mongo mailapi json
	mailers mailapi "$1"
	if grep -rl templ go.mod views; then fail "templ was added without html"; fi
	grep -q '^MAIL_FROM=' .env.example || fail "the settings are not in .env.example"
	drop_database
	step "mail api passed"
}

page() {
	curl -sS -H 'Accept: text/html' -b "$TMPDIR/cookies" -c "$TMPDIR/cookies" -w '\n%{http_code} %{redirect_url}\n' "$@" | tee "$TMPDIR/page.txt"
}

expect_page() {
	tail -n 1 "$TMPDIR/page.txt" | grep -q "^$1" || fail "expected $1"
	grep -qF "$2" "$TMPDIR/page.txt" || fail "the page does not contain $2"
}

send() {
	local path=$1 body=$2
	shift 2
	curl -sS -X POST -H 'Accept: application/json' -H 'Content-Type: application/json' -d "$body" -w '\n%{http_code}\n' "$@" "$app$path" | tee "$TMPDIR/answer.txt"
}

expect_answer() {
	[[ $(tail -n 1 "$TMPDIR/answer.txt") == "$1" ]] || fail "expected $1"
	grep -qF "$2" "$TMPDIR/answer.txt" || fail "the answer does not contain $2"
}

field() {
	sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p" "$TMPDIR/answer.txt"
}

expect_access() {
	curl -sS -o /dev/null -w '%{http_code}\n' -H 'Accept: application/json' -H "Authorization: Bearer $1" "$app/accounts" | grep "$2" || fail "$3"
}

start_tokens() {
	local port=$1
	shift
	env "$@" APP_URL="$app" ADDRESS="127.0.0.1:$port" "$TMPDIR/server" >"$TMPDIR/tokens.txt" 2>&1 &
	server=$!
	wait_for "$port" /health '"ok"' "$TMPDIR/tokens.txt"
}

sign_in_tokens() {
	local port=$1 app=http://127.0.0.1:$1 server access refresh signed_out secret
	refuse_to_start "$port" TOKEN_KEY TOKEN_KEY=c2hvcnQ=
	refuse_to_start "$port" TOKEN_ALGORITHM TOKEN_ALGORITHM=none
	refuse_to_start "$port" TOKEN_GRACE TOKEN_GRACE=0s
	refuse_to_start "$port" TOKEN_GRACE TOKEN_GRACE=2m
	refuse_to_start "$port" TOKEN_LIFETIME TOKEN_LIFETIME=soon
	refuse_to_start "$port" TOKEN_SESSION_CHECK TOKEN_SESSION_CHECK=never

	step "an app signs in, refreshes and signs out"
	start_tokens "$port" TOKEN_GRACE=10s
	send /sign-in '{"email":"ada@example.com","password":"wrong"}'
	expect_answer 401 'Wrong email or password.'
	send /sign-in '{"email":'
	expect_answer 400 'JSON'
	send /sign-in '{"email":"ada@example.com","password":"staple battery horse"}' -c "$TMPDIR/tokencookies"
	expect_answer 200 '"tokenType":"Bearer"'
	if grep -q session "$TMPDIR/tokencookies"; then fail "tokens came with a cookie"; fi
	access=$(field accessToken) refresh=$(field refreshToken)
	expect_access "$access" 200 "the access token is not accepted"
	expect_access "${access}x" 401 "a changed access token is accepted"
	send /refresh "{\"refreshToken\":\"$refresh\"}"
	expect_answer 200 '"accessToken"'
	expect_access "$access" 401 "an old access token still works after a refresh"
	access=$(field accessToken) signed_out=$(field refreshToken)
	send /refresh "{\"refreshToken\":\"$refresh\"}"
	expect_answer 200 "$signed_out"
	sleep 10.5
	send /refresh "{\"refreshToken\":\"$refresh\"}"
	expect_answer 401 'Sign in again.'
	expect_access "$access" 401 "a reused refresh token did not end the family"
	wait_for_text "$TMPDIR/tokens.txt" 'used twice'
	send /refresh "{\"refreshToken\":\"$signed_out\"}"
	expect_answer 401 'Sign in again.'
	send /sign-in '{"email":"ada@example.com","password":"staple battery horse"}'
	access=$(field accessToken)
	send /sign-out '{}' -H "Authorization: Bearer $access"
	expect_answer 204 ''
	expect_access "$access" 401 "the access token still works after signing out"
	send /sign-in '{"email":"ada@example.com","password":"staple battery horse"}'
	access=$(field accessToken) refresh=$(field refreshToken)
	expect "$port" /.well-known/jwks.json application/json 404 ''
	if grep -qF "$refresh" "$TMPDIR/tokens.txt"; then fail "a refresh token was logged"; fi
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"

	step "a new key with another algorithm"
	secret=$(sed -n 's/^TOKEN_KEY=//p' .env)
	start_tokens "$port" TOKEN_ALGORITHM=eddsa TOKEN_KEY="$(openssl genpkey -algorithm ed25519)" TOKEN_KEY_ID=new TOKEN_PREVIOUS_KEY="$secret" TOKEN_SESSION_CHECK=refresh
	expect_access "$access" 200 "a token of the previous key is not accepted"
	send /refresh "{\"refreshToken\":\"$refresh\"}"
	expect_answer 200 '"accessToken"'
	expect_access "$(field accessToken)" 200 "a token of the new key is not accepted"
	expect_access "$access" 200 "the session is read although it is only checked on refresh"
	expect "$port" /.well-known/jwks.json application/json 200 '"kid":"new"'
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
}

clerk_event() {
	local port=$1 secret=$2 body=$3 id=msg_verify timestamp signature
	timestamp=$(date +%s)
	signature=$(printf '%s.%s.%s' "$id" "$timestamp" "$body" | openssl dgst -sha256 -mac HMAC -macopt "hexkey:$(printf '%s' "$secret" | base64 -d | od -An -v -tx1 | tr -d ' \n')" -binary | base64)
	curl -sS -o /dev/null -w '%{http_code}\n' -H 'Content-Type: application/json' -H "svix-id: $id" -H "svix-timestamp: $timestamp" -H "svix-signature: v1,$signature" -d "$body" "http://127.0.0.1:$port/webhooks/clerk"
}

clerk_pages() {
	local port=$1 server before app=http://127.0.0.1:$1 secret key
	create_with_mongo clerkapp html,json
	fibril g resource note title:string!

	step "fibril g auth --provider clerk"
	before=$(snapshot)
	fibril g auth --provider clerk --dry-run
	[[ $(snapshot) == "$before" ]] || fail "--dry-run changed files"
	fibril g auth --provider clerk | tee "$TMPDIR/auth.txt"
	grep -q 'routers/note/routes.go$' "$TMPDIR/auth.txt" || fail "the command does not say which routes stay open"
	go tool fibrillint ./... 2>&1 | tee "$TMPDIR/lint.txt" && fail "fibrillint accepted routes where anyone can change data"
	grep -qF 'Anyone can change data with POST /notes.' "$TMPDIR/lint.txt" || fail "fibrillint did not report the public write"
	sed -i 's|conventions.Public|router.middlewares.Authentication.RequireUser|' routers/note/routes.go
	sed -i 's|typestest.NewDeps()|typestest.NewSignedInDeps()|' handlers/note/*_test.go
	make lint
	make verify
	before=$(snapshot)
	fibril g auth --provider clerk
	[[ $(snapshot) == "$before" ]] || fail "installing Clerk twice changed files"
	if grep -rn 't.Skip' handlers views; then fail "sign-in got tests to fill in"; fi

	step "a page for signed-in people"
	fibril g handler accounts index
	fibril g resource guide title:string!
	fibril g resource user email:string --skip-model
	if grep -L RequireUser routers/{accounts,guide,user}/routes.go | grep .; then fail "a new route does not ask for a signed-in user"; fi
	if grep -rn 't.Skip' handlers views; then fail "routes for signed-in people got tests to fill in"; fi
	make lint
	make verify
	sed -i 's|router.middlewares.Authentication.RequireUser|conventions.Public|' routers/guide/routes.go
	sed -i 's|"publicWrites": \[|&\n    "PUT /nowhere",|' fibril.json
	go tool fibrillint ./... 2>&1 | tee "$TMPDIR/lint.txt" && fail "fibrillint accepted a public resource"
	grep -qF 'No public route uses "PUT /nowhere"' "$TMPDIR/lint.txt" || fail "fibrillint did not report an entry that nothing uses"

	step "Clerk's settings are checked when the server starts"
	fibril db:migrate
	go build -o "$TMPDIR/server" ./cmd/server
	secret=$(printf 'the secret of the webhook' | base64)
	key=pk_test_$(printf 'clerk.example.test$' | base64)
	refuse_to_start "$port" CLERK_ISSUER CLERK_ISSUER=
	export CLERK_ISSUER=https://clerk.example.test CLERK_SECRET_KEY=sk_test_verify CLERK_PUBLISHABLE_KEY=$key CLERK_WEBHOOK_SECRET=whsec_$secret CLERK_AUTHORIZED_PARTIES="$app, https://example.com"
	refuse_to_start "$port" CLERK_SECRET_KEY CLERK_SECRET_KEY=pk_test
	refuse_to_start "$port" CLERK_SECRET_KEY CLERK_SECRET_KEY=sk_live_verify
	refuse_to_start "$port" CLERK_PUBLISHABLE_KEY "CLERK_PUBLISHABLE_KEY=pk_test_$(printf 'other.example.test$' | base64)"
	refuse_to_start "$port" CLERK_WEBHOOK_SECRET CLERK_WEBHOOK_SECRET=nope
	refuse_to_start "$port" CLERK_AUTHORIZED_PARTIES CLERK_AUTHORIZED_PARTIES=
	refuse_to_start "$port" CLERK_ACCEPT_MISSING_PARTY CLERK_ACCEPT_MISSING_PARTY=perhaps

	step "Clerk's pages and webhooks"
	ADDRESS=127.0.0.1:$port "$TMPDIR/server" >"$TMPDIR/server.txt" 2>&1 &
	server=$!
	wait_for "$port" /health '"ok"' "$TMPDIR/server.txt"
	page "$app/accounts"
	expect_page 303 "/sign-in?return_to="
	expect "$port" /accounts application/json 401 ''
	page "$app/sign-in?return_to=/accounts"
	expect_page 200 'data-return-to="/accounts"'
	expect_page 200 "data-clerk-publishable-key=\"$key\""
	expect_page 200 'src="https://clerk.example.test/npm/@clerk/clerk-js@'
	page "$app/guides/new"
	expect_page 200 "data-clerk-publishable-key"
	clerk_event "$port" "$secret" '{"type":"user.deleted","data":{"id":"user_nobody"}}' | grep 204 || fail "a signed webhook was refused"
	clerk_event "$port" "$(printf 'another secret' | base64)" '{"type":"user.deleted","data":{"id":"user_nobody"}}' | grep 400 || fail "a webhook with a wrong signature was accepted"
	curl -sS -o /dev/null -w '%{http_code}\n' -d '{}' "$app/webhooks/clerk" | grep 400 || fail "an unsigned webhook was accepted"
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
	unset CLERK_ISSUER CLERK_SECRET_KEY CLERK_PUBLISHABLE_KEY CLERK_WEBHOOK_SECRET CLERK_AUTHORIZED_PARTIES
	if command -v node >/dev/null; then
		node "$repo/verify/clerk_page.mjs" views/components/clerk.templ
	elif [[ -n ${CI:-} ]]; then
		fail "CI needs Node.js to run the script of Clerk's pages"
	fi
	drop_database
	step "Clerk pages passed"
}

storage() {
	local port=$1 name=AAAAAAAAAAAAAAAAAAAAAAAAAA before server answer
	create_with_mongo files json
	step "fibril g storage"
	if fibril storage:clean >"$TMPDIR/clean.txt" 2>&1; then fail "a project without a storage was cleaned"; fi
	grep -q 'run fibril g storage first' "$TMPDIR/clean.txt" || fail "nothing says how to add a storage"
	before=$(snapshot)
	fibril g storage --dry-run
	[[ $(snapshot) == "$before" ]] || fail "--dry-run changed files"
	fibril g storage
	before=$(snapshot)
	fibril g storage
	[[ $(snapshot) == "$before" ]] || fail "adding the storage twice changed files"
	make lint
	make verify

	step "the server needs to know where files go"
	go build -o "$TMPDIR/server" ./cmd/server
	refuse_to_start "$port" 'STORAGE is not set' STORAGE=
	refuse_to_start "$port" 'STORAGE is "nope"' STORAGE=nope
	refuse_to_start "$port" 'STORAGE_VIEW_LIFETIME is "soon"' STORAGE_VIEW_LIFETIME=soon
	if grep -q '^goroutine' "$TMPDIR/refused.txt"; then fail "a wrong setting ends in a stack trace"; fi

	step "public files have a permanent link"
	ADDRESS=127.0.0.1:$port "$TMPDIR/server" >"$TMPDIR/server.txt" 2>&1 &
	server=$!
	wait_for "$port" /health '"ok"' "$TMPDIR/server.txt"
	git check-ignore storage/signing.key || fail "stored files are not ignored"
	printf hello >"storage/public/$name"
	printf '{"type": "text/plain", "createdAt": "2026-01-01T00:00:00Z"}' >"storage/public/$name.json"
	answer=$(curl -sSL -r 1-3 -w '\n%{http_code} %{num_redirects} %{content_type}' "http://127.0.0.1:$port/storage/public/$name")
	echo "$answer"
	[[ $answer == $'ell\n206 1 text/plain' ]] || fail "the public file was not served"
	expect "$port" "/storage/files/$name" application/json 404 ''
	expect "$port" /storage/signing.key application/json 404 ''
	fibril routes | tee "$TMPDIR/routes.txt"
	grep -q /health "$TMPDIR/routes.txt" || fail "the routes are missing"
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"

	step "fibril storage:clean"
	printf hell >"storage/uploads/$name-5.partial"
	printf '{"type": "text/plain", "createdAt": "2026-01-01T00:00:00Z"}' >"storage/uploads/$name-5.json"
	fibril storage:clean --dry-run
	[[ -e storage/uploads/$name-5.json ]] || fail "--dry-run removed an upload"
	fibril storage:clean 2>&1 | tee "$TMPDIR/clean.txt"
	grep -q 'uploads removed: 1,' "$TMPDIR/clean.txt" || fail "the old upload was not counted"
	[[ -z $(ls storage/uploads) && -e storage/public/$name ]] || fail "the wrong files were removed"
	"$TMPDIR/server" storage:clean 2>&1 | tee "$TMPDIR/clean.txt"
	grep -q 'uploads removed: 0,' "$TMPDIR/clean.txt" || fail "the server program did not clean"
	drop_database
	step "storage passed"
}

sign_in_pages() {
	local port=$1 server before app=http://127.0.0.1:$1 token session grace
	create_with_mongo signin html,json

	step "fibril g auth --provider password"
	before=$(snapshot)
	fibril g auth --provider password --dry-run
	[[ $(snapshot) == "$before" ]] || fail "--dry-run changed files"
	fibril g auth --provider password
	make lint
	make verify
	before=$(snapshot)
	fibril g auth --provider password
	[[ $(snapshot) == "$before" ]] || fail "installing sign-in twice changed files"
	if grep -rn 't.Skip' handlers views; then fail "sign-in got tests to fill in"; fi

	step "a page for signed-in people"
	fibril g handler accounts index
	fibril g resource invoice title:string! total:int
	fibril g resource user email:string! --skip-model
	if grep -L RequireUser routers/{accounts,invoice,user}/routes.go | grep .; then fail "a new route does not ask for a signed-in user"; fi
	if grep -rn 't.Skip' handlers views; then fail "routes for signed-in people got tests to fill in"; fi
	make lint
	make verify

	step "people sign up, sign out, reset their password and sign in"
	fibril db:migrate
	go build -o "$TMPDIR/server" ./cmd/server
	refuse_to_start "$port" APP_URL APP_URL=nope
	refuse_to_start "$port" TRUSTED_PROXIES TRUSTED_PROXIES=nope
	APP_URL=$app ADDRESS=127.0.0.1:$port "$TMPDIR/server" >"$TMPDIR/server.txt" 2>&1 &
	server=$!
	wait_for "$port" /health '"ok"' "$TMPDIR/server.txt"
	page "$app/accounts"
	expect_page 303 "/sign-in?return_to="
	expect "$port" /accounts application/json 401 ''
	page -d email=ada@example.com -d password=short "$app/sign-up"
	expect_page 422 ada@example.com
	page -d email=Ada@Example.com --data-urlencode 'password=correct horse battery' "$app/sign-up"
	expect_page 303 "$app/"
	grep -q '^#HttpOnly.*session' "$TMPDIR/cookies" || fail "the session cookie is not HttpOnly"
	page "$app/accounts"
	expect_page 200 ''
	session=$(awk '$6 == "session" { print $7 }' "$TMPDIR/cookies")
	curl -sS -o /dev/null -w '%{http_code}\n' -H 'Accept: application/json' -b "session=$session" "$app/accounts" | grep 200 || fail "JSON does not accept the session cookie"
	curl -sS -o /dev/null -w '%{http_code}\n' -X POST -H 'Accept: application/json' -H 'Sec-Fetch-Site: cross-site' -H 'Origin: https://evil.example' -b "session=$session" "$app/sign-out" | grep 403 || fail "another site can use the session cookie"
	page -X POST "$app/sign-out"
	expect_page 303 "$app/sign-in"
	curl -sS -o /dev/null -w '%{http_code}\n' -H 'Accept: application/json' -b "session=$session" "$app/accounts" | grep 401 || fail "the old session still works after signing out"

	page -d email=nobody@example.com "$app/forgot-password"
	expect_page 303 "$app/sign-in"
	page -d email=ada@example.com "$app/forgot-password"
	expect_page 303 "$app/sign-in"
	page "$app/sign-in"
	expect_page 200 'If that email exists, we sent a link'
	wait_for_text "$TMPDIR/server.txt" 'reset-password?token='
	[[ $(grep -c '^To: ' "$TMPDIR/server.txt") == 1 ]] || fail "an unknown email got a message"
	token=$(sed -n 's/.*reset-password?token=//p' "$TMPDIR/server.txt" | head -n 1)
	page --data-urlencode "token=$token" --data-urlencode 'password=staple battery horse' "$app/reset-password"
	expect_page 303 "$app/sign-in"
	page --data-urlencode "token=$token" --data-urlencode 'password=another long password' "$app/reset-password"
	expect_page 422 ''
	page -d email=ada@example.com --data-urlencode 'password=correct horse battery' "$app/sign-in"
	expect_page 422 ada@example.com
	page -d email=ada@example.com --data-urlencode 'password=staple battery horse' "$app/sign-in"
	expect_page 303 "$app/"

	step "deleting a user deletes what they signed in with"
	curl -sS -o /dev/null -w '%{http_code}\n' -c "$TMPDIR/grace" -d email=grace@example.com --data-urlencode 'password=correct horse battery' "$app/sign-up" | grep 303 || fail "a second person could not sign up"
	page -d email=grace@example.com "$app/forgot-password"
	expect_page 303 "$app/sign-in"
	wait_for_text "$TMPDIR/server.txt" 'To: grace@example.com'
	sign_in_data
	grep -q '^passwords 2$' "$TMPDIR/signindata.txt" || fail "two people do not have two passwords"
	grep -q '^password_resets 1$' "$TMPDIR/signindata.txt" || fail "the link to reset a password is not in the database"
	grace=$(awk '$1 == "users" && $2 == "grace@example.com" { print $3 }' "$TMPDIR/signindata.txt" | grep -oE '[0-9a-f]{24}')
	curl -sS -o /dev/null -w '%{http_code}\n' -X DELETE -H 'Accept: application/json' -b "$TMPDIR/cookies" "$app/users/$grace" | grep 204 || fail "the user was not deleted"
	sign_in_data
	grep -q '^passwords 1$' "$TMPDIR/signindata.txt" || fail "the password of a deleted user is still there"
	grep -q '^password_resets 0$' "$TMPDIR/signindata.txt" || fail "the reset link of a deleted user is still there"
	if grep "$grace" "$TMPDIR/signindata.txt"; then fail "a deleted user left something behind"; fi
	page "$app/accounts"
	expect_page 200 ''
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
	sign_in_tokens "$port"
	drop_database

	step "sign-in in a project that got its pages later"
	create_with_mongo later json
	sed -i 's/"json"/"html", "json"/' fibril.json
	sed -i '0,/^\/\/go:generate/s||//go:generate go tool templ generate -path ../..\n&|' cmd/server/generate.go
	go get -tool github.com/a-h/templ/cmd/templ
	fibril g auth --provider password
	make lint
	make verify
	step "sign-in pages passed"
}

install_api() {
	local name=$1 provider=$2 before
	create_with_mongo "$name" json
	step "fibril g auth --provider $provider without pages"
	before=$(snapshot)
	fibril g auth --provider "$provider" --dry-run
	[[ $(snapshot) == "$before" ]] || fail "--dry-run changed files"
	fibril g auth --provider "$provider"
	if grep -rlE 'templ |SetSessionCookie|clerkpage|ReadsCookie: *true|ShowSignIn|conventions.HTML' go.mod cmd handlers middlewares routers types views --include=*.go --include=*.templ --include=go.mod --exclude=*_test.go | grep .; then fail "sign-in added pages or cookies"; fi
	make lint
	make verify
	before=$(snapshot)
	fibril g auth --provider "$provider"
	[[ $(snapshot) == "$before" ]] || fail "installing sign-in twice changed files"
	fibril g handler accounts index
	fibril g resource invoice title:string! total:int
	if grep -L RequireUser routers/{accounts,invoice}/routes.go | grep .; then fail "a new route does not ask for a signed-in user"; fi
	if grep -rn 't.Skip' handlers views; then fail "sign-in got tests to fill in"; fi
	make lint
	make verify
	fibril db:migrate
	go build -o "$TMPDIR/server" ./cmd/server
}

add_pages() {
	step "pages added to an API that people sign in to"
	sed -i 's/"json"/"html", "json"/' fibril.json
	sed -i '0,/^\/\/go:generate/s||//go:generate go tool templ generate -path ../..\n&|' cmd/server/generate.go
	go get -tool github.com/a-h/templ/cmd/templ
	fibril g auth --provider "$1"
	grep -q 'RequireUser("/sign-in")' middlewares/authentication/new.go || fail "signed-out visitors are not sent to the new page"
	make lint
	make verify
}

expect_signed_out() {
	curl -sS -o /dev/null -D - -H "Accept: $1" "$app/accounts" | tee "$TMPDIR/signedout.txt"
	grep -q ' 401' "$TMPDIR/signedout.txt" || fail "a signed-out $1 request did not get a 401"
	grep -qi '^www-authenticate: Bearer' "$TMPDIR/signedout.txt" || fail "the 401 does not ask for a token"
}

hash_with() {
	local port=$1 algorithm=$2 prefix=$3 server long
	step "passwords are hashed with $algorithm"
	refuse_to_start "$port" 'PASSWORD_ALGORITHM: ' PASSWORD_ALGORITHM="${algorithm}x"
	start_tokens "$port" PASSWORD_ALGORITHM="$algorithm"
	send /sign-in '{"email":"ada@example.com","password":"another password"}'
	expect_answer 401 'Wrong email or password.'
	send /sign-in '{"email":"ada@example.com","password":"staple battery horse"}'
	expect_answer 200 '"tokenType":"Bearer"'
	sign_in_data
	grep '^passwords ' "$TMPDIR/signindata.txt" | grep -qF "$prefix" || fail "signing in did not move the password to $algorithm"
	if [[ $algorithm == bcrypt ]]; then
		long=$(printf 'a%.0s' {1..73})
		send /sign-up "{\"email\":\"long@example.com\",\"password\":\"$long\"}"
		expect_answer 422 'at most 72 characters'
	fi
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
}

sign_in_api() {
	local port=$1 server app=http://127.0.0.1:$1 token
	install_api signinapi password

	step "people sign up and reset their password without pages"
	refuse_to_start "$port" FRONTEND_URL FRONTEND_URL=nope
	refuse_to_start "$port" APP_URL APP_URL=
	start_tokens "$port" FRONTEND_URL=https://shop.example.com
	expect_signed_out application/json
	expect_signed_out "*/*"
	send /sign-up '{"email":"ada@example.com","password":"short"}'
	expect_answer 422 '"password":'
	send /sign-up '{"email":"ada@example.com","password":"correct horse battery"}'
	expect_answer 201 '"tokenType":"Bearer"'
	expect_access "$(field accessToken)" 200 "the token of a new account is not accepted"
	send /forgot-password '{"email":"ada@example.com"}'
	expect_answer 202 'If that email exists'
	wait_for_text "$TMPDIR/tokens.txt" 'https://shop.example.com/reset-password?token='
	token=$(sed -n 's/.*reset-password?token=//p' "$TMPDIR/tokens.txt" | head -n 1)
	send /reset-password "{\"token\":\"$token\",\"password\":\"staple battery horse\"}"
	expect_answer 204 ''
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
	hash_with "$port" bcrypt '$2a$12$'
	hash_with "$port" pbkdf2-sha256 '$pbkdf2-sha256$i=600000'
	hash_with "$port" argon2id '$argon2id$'
	sign_in_tokens "$port"
	drop_database
	add_pages password
	step "sign-in api passed"
}

clerk_api() {
	local port=$1 server app=http://127.0.0.1:$1 secret
	install_api clerkjson clerk

	step "Clerk's settings and webhooks without pages"
	secret=$(printf 'the secret of the webhook' | base64)
	export CLERK_ISSUER=https://clerk.example.test CLERK_SECRET_KEY=sk_test_verify CLERK_WEBHOOK_SECRET=whsec_$secret
	refuse_to_start "$port" CLERK_ISSUER CLERK_ISSUER=
	refuse_to_start "$port" CLERK_SECRET_KEY CLERK_SECRET_KEY=
	refuse_to_start "$port" CLERK_AUTHORIZED_PARTIES CLERK_AUTHORIZED_PARTIES=
	ADDRESS=127.0.0.1:$port "$TMPDIR/server" >"$TMPDIR/server.txt" 2>&1 &
	server=$!
	wait_for "$port" /health '"ok"' "$TMPDIR/server.txt"
	expect_signed_out application/json
	expect_signed_out "*/*"
	expect "$port" /sign-in application/json 404 ''
	clerk_event "$port" "$secret" '{"type":"user.deleted","data":{"id":"user_nobody"}}' | grep 204 || fail "a signed webhook was refused"
	clerk_event "$port" "$(printf 'another secret' | base64)" '{"type":"user.deleted","data":{"id":"user_nobody"}}' | grep 400 || fail "a webhook with a wrong signature was accepted"
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
	unset CLERK_ISSUER CLERK_SECRET_KEY CLERK_WEBHOOK_SECRET
	drop_database
	add_pages clerk
	step "clerk api passed"
}

rm -rf "$evidence" && mkdir -p "$evidence" "$bin"
cd "$repo"
go build -o "$bin/" ./cmd/...
export PATH=$bin:$PATH

names=()
pids=()

switch_provider() {
	local provider=$1 before
	step "fibril g auth --provider $provider in a project with the other one"
	before=$(snapshot)
	fibril g auth --provider "$provider" --dry-run
	[[ $(snapshot) == "$before" ]] || fail "--dry-run changed files"
	fibril g auth --provider "$provider" | tee "$TMPDIR/switch.txt"
	grep -q 'sign in again' "$TMPDIR/switch.txt" || fail "nobody is told that people have to sign in again"
	make lint
	make verify
	before=$(snapshot)
	fibril g auth --provider "$provider"
	[[ $(snapshot) == "$before" ]] || fail "switching twice changed files"
	fibril db:migrate
	go build -o "$TMPDIR/server" ./cmd/server
}

refuse_switch() {
	local provider=$1 file=$2 want=$3 before
	mkdir -p "$(dirname "$file")"
	cat >"$file"
	go generate ./...
	go vet ./... || fail "$file does not compile before the switch"
	before=$(snapshot)
	if fibril g auth --provider "$provider" --force >"$TMPDIR/refused.txt" 2>&1; then fail "the switch broke $file"; fi
	cat "$TMPDIR/refused.txt"
	grep -qF "$want" "$TMPDIR/refused.txt" || fail "the switch did not say $want"
	[[ $(snapshot) == "$before" ]] || fail "a refused switch changed files"
	rm "$file"
	rm -f "${file%.templ}_templ.go"
}

stop_switch() {
	local provider=$1 before switching
	printf 'package handlers\n\n//go:generate sh -c "test -e %s || { touch %s; sleep 30; }"\n' "$TMPDIR/paused" "$TMPDIR/paused" >handlers/pause.go
	before=$(snapshot)
	fibril g auth --provider "$provider" >"$TMPDIR/stopped.txt" 2>&1 &
	switching=$!
	wait_for_file "$TMPDIR/paused"
	[[ $(snapshot) != "$before" ]] || fail "the switch was stopped before it wrote anything"
	kill -TERM "$switching"
	if wait "$switching"; then fail "a stopped switch succeeded"; fi
	cat "$TMPDIR/stopped.txt"
	grep -q 'was stopped, so every file is back' "$TMPDIR/stopped.txt" || fail "nobody is told that the switch was stopped"
	[[ $(snapshot) == "$before" ]] || fail "a stopped switch changed files"
	rm handlers/pause.go
}

link_clerk_user() {
	mkdir cmd/link
	cat >cmd/link/main.go <<-'GO'
		package main

		import (
			"context"
			"errors"
			"log"

			"github.com/waasi/fibril/pkgs/data/accounts"
			"github.com/waasi/fibril/pkgs/data/mongo"

			"switching/pkgs/models/users"
			stores "switching/pkgs/mongo"
		)

		func main() {
			ctx := context.Background()
			database, err := mongo.Connect(ctx)
			if err != nil {
				log.Fatal(err)
			}
			people := accounts.NewClerk[users.User](stores.NewUserStore(database), users.NewAccount)
			_, linkErr := people.SaveClerkUser(ctx, "user_ada", "ada@example.com")
			_, otherErr := people.SaveClerkUser(ctx, "user_other", "")
			_, sameErr := people.SaveClerkUser(ctx, "user_other", "ada@example.com")
			if err := errors.Join(linkErr, otherErr, sameErr, people.DeleteByClerkID(ctx, "user_other")); err != nil {
				log.Fatal(err)
			}
			count, err := stores.NewUserStore(database).Collection().CountDocuments(ctx, map[string]any{})
			if err != nil || count != 2 {
				log.Fatal("the account was not linked: ", count, err)
			}
		}
	GO
	go run ./cmd/link
	rm -r cmd/link
}

switch_pages() {
	local port=$1 server app=http://127.0.0.1:$1 access token person
	create_with_mongo switching html,json
	fibril g auth --provider password
	fibril g handler accounts index
	fibril g resource invoice title:string! total:int
	fibril db:migrate
	go build -o "$TMPDIR/server" ./cmd/server
	start_tokens "$port" TOKEN_SESSION_CHECK=always
	for person in ada grace; do
		send /sign-up "{\"email\":\"$person@example.com\",\"password\":\"correct horse battery\"}"
		expect_answer 201 '"tokenType":"Bearer"'
	done
	access=$(field accessToken)
	expect_access "$access" 200 "the token of a new account is not accepted"
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"

	step "a switch that breaks the project's own code changes nothing"
	refuse_switch clerk handlers/accounts/own.go Passwords <<<$'package accounts\n\nimport "switching/types"\n\nfunc own(deps types.Deps) any {\n\tsignIn := deps.Auth\n\treturn signIn.Passwords\n}'
	refuse_switch clerk views/accounts/own.templ FormData <<<$'package accounts\n\nimport "switching/views/authentication"\n\ntempl Own(form authentication.FormData) {\n\t<p>{ form.Email }</p>\n}'
	stop_switch clerk

	switch_provider clerk
	if grep -rnE 'Passwords|ratelimit|ResetPassword' cmd handlers middlewares routers types views --include=*.go --include=*.templ | grep .; then fail "sign-in with a password was left behind"; fi
	step "people keep their accounts with Clerk"
	start_tokens "$port" CLERK_ISSUER=https://clerk.example.test CLERK_SECRET_KEY=sk_test_verify CLERK_PUBLISHABLE_KEY="pk_test_$(printf 'clerk.example.test$' | base64)" CLERK_AUTHORIZED_PARTIES="$app"
	expect_signed_out application/json
	expect_access "$access" '^[45]' "a token of the password sign-in still works"
	send /refresh '{"refreshToken":"old"}'
	expect_answer 404 ''
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
	link_clerk_user

	refuse_switch password handlers/authentication/own.go 'renderProblems redeclared' <<<$'package authentication\n\nfunc renderProblems() {}\n\nvar _ = renderProblems'
	switch_provider password
	if grep -rnE '@clerk\(|clerkpage|Webhooks' cmd handlers middlewares routers types views --include=*.go --include=*.templ | grep .; then fail "sign-in with Clerk was left behind"; fi
	step "whoever set the password of a linked account can't use it anymore"
	start_tokens "$port" TOKEN_SESSION_CHECK=always
	expect_access "$access" 401 "a token from before the switch works again"
	send /sign-in '{"email":"ada@example.com","password":"correct horse battery"}'
	expect_answer 401 'Wrong email or password.'
	send /sign-in '{"email":"grace@example.com","password":"correct horse battery"}'
	expect_answer 200 '"tokenType":"Bearer"'
	send /forgot-password '{"email":"ada@example.com"}'
	expect_answer 202 'If that email exists'
	wait_for_text "$TMPDIR/tokens.txt" 'reset-password?token='
	token=$(sed -n 's/.*reset-password?token=//p' "$TMPDIR/tokens.txt" | head -n 1)
	send /reset-password "{\"token\":\"$token\",\"password\":\"staple battery horse\"}"
	expect_answer 204 ''
	send /sign-in '{"email":"ada@example.com","password":"staple battery horse"}'
	expect_answer 200 '"tokenType":"Bearer"'
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
	drop_database
	step "switching with pages passed"
}

switch_api() {
	local port=$1 server app=http://127.0.0.1:$1
	create_with_mongo switchapi json
	fibril g auth --provider clerk
	fibril g handler accounts index
	fibril db:migrate
	switch_provider password
	start_tokens "$port" FRONTEND_URL=https://shop.example.com
	send /sign-up '{"email":"ada@example.com","password":"correct horse battery"}'
	expect_answer 201 '"tokenType":"Bearer"'
	expect_access "$(field accessToken)" 200 "the token of a new account is not accepted"
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
	switch_provider clerk
	if find . -name '*.templ' | grep .; then fail "switching added pages"; fi
	drop_database
	step "switching without pages passed"
}

docs_site() {
	export TMPDIR=$work/tmp-docs
	mkdir -p "$TMPDIR" "$work/docs-parent"
	(cd "$repo" && git ls-files -z | tar -c --null -T -) | tar -x -C "$work/docs-parent"
	cd "$work/docs-parent/docs"
	step "the docs build"
	npm ci --ignore-scripts --no-audit --no-fund
	npm test
	npm run build
	step "docs passed"
}

docs_examples() {
	export TMPDIR=$work/tmp-examples
	mkdir -p "$TMPDIR"
	step "the examples in the docs work"
	"$repo/verify/examples.sh"
	step "examples passed"
}

stored_files() {
	find "storage/$1" -type f ! -name '*.json' | wc -l
}

file_resource() {
	fibril g resource episode title:string! 'cover:image?' audio:audio! 'clips:[]video' 'tracks:[]{name:string!,notes:file?}' | tee "$TMPDIR/episode.txt"
	grep -q 'create  cmd/server/storage.go' "$TMPDIR/episode.txt" || fail "a resource with files did not bring its storage"
	fibril g resource album title:string! 'tracks:[]{name:string!,audio:audio!}'
	fibril g model podcast title:string! 'cover:image?'
	fibril g resource podcast title:string! --skip-model
	grep -q 'recordFiles.Delete(' handlers/podcast/delete_podcast.go || fail "pages that don't show the files of a model don't delete them"
	make verify
}

file_pages() {
	local port=$1 app=http://127.0.0.1:$1 server video cover audio notes id peak unsaved page
	create_with_mongo media html,json
	step "a resource with every type of file"
	file_resource
	if ! command -v node >/dev/null; then
		[[ -z ${CI:-} ]] || fail "CI needs Node.js to upload files"
		drop_database
		return
	fi
	upload() { node "$repo/verify/upload.mjs" "$app" /episodes/uploads "$@"; }
	field_of() { node -p "JSON.parse(require('fs').readFileSync(process.argv[1], 'utf8'))$2" "$1"; }

	step "pages upload, show, play and delete files"
	fibril db:migrate
	go build -o "$TMPDIR/server" ./cmd/server
	ADDRESS=127.0.0.1:$port "$TMPDIR/server" >"$TMPDIR/server.txt" 2>&1 &
	server=$!
	wait_for "$port" /health '"ok"' "$TMPDIR/server.txt"
	submit "$port" /episodes 422 'Audio is required' -d 'title=One&audio.key='
	expect "$port" /episodes/new text/html 200 'data-upload="/episodes/uploads"'
	for page in episodes albums; do
		curl -sS -H 'Accept: text/html' "$app/$page/new" >"$TMPDIR/$page.html"
		node "$repo/verify/upload_form.mjs" "$TMPDIR/$page.html"
	done
	cover=$(upload cover 'my cover.png' image/png 2000)
	audio=$(upload audio intro.mp3 audio/mpeg 5000)
	video=$(upload 'clips[0]' clip.mp4 video/mp4 5000000)
	notes=$(upload 'tracks[0].notes' notes.pdf application/pdf 3000)
	submit "$port" /episodes 303 /episodes/ -d title=One --data-urlencode "cover.key=$cover" --data-urlencode 'cover.name=my cover.png' \
		--data-urlencode "audio.key=$audio" -d audio.name=intro.mp3 -d clips= --data-urlencode "clips[0].key=$video" -d 'clips[0].name=clip.mp4' \
		-d tracks= -d 'tracks[0].name=First' --data-urlencode "tracks[0].notes.key=$notes" -d 'tracks[0].notes.name=notes.pdf'
	id=${location##*/}
	for text in '<img src="/storage/files/' 'alt="my cover.png"' '<audio controls' '<video controls' 'notes.pdf</a>'; do
		expect "$port" "/episodes/$id" text/html 200 "$text" >/dev/null
	done
	[[ $(stored_files uploads) == 0 && $(stored_files files) == 4 ]] || fail "the uploads were not kept: $(find storage -type f)"
	curl -sS -H 'Accept: application/json' "$app/episodes/$id" >"$TMPDIR/episode.json"
	curl -sS -r 4999990-4999999 -o "$TMPDIR/range" -w '%{http_code} %{content_type} %{size_download}\n' "$app$(field_of "$TMPDIR/episode.json" '.clips[0].url')" | tee "$TMPDIR/range.txt"
	grep -qx '206 video/mp4 10' "$TMPDIR/range.txt" || fail "the video can't be played from the middle"
	curl -sS -o /dev/null -D - "$app$(field_of "$TMPDIR/episode.json" '.tracks[0].notes.url')" | tee "$TMPDIR/headers.txt"
	grep -qi 'content-disposition: attachment; filename=notes.pdf' "$TMPDIR/headers.txt" || fail "a file is not downloaded with its name"
	curl -sS -o /dev/null -w '%{http_code}\n' "$app/storage/$(field_of "$TMPDIR/episode.json" .cover.key)" | grep 404 || fail "a private file can be opened without a signed link"

	step "the examples of the storage guide"
	node "$repo/verify/upload_examples.mjs" "$app" "$repo/docs/snippets/uploads" >"$TMPDIR/examples.txt"
	cat "$TMPDIR/examples.txt"
	id=$(tail -n 1 "$TMPDIR/examples.txt")
	[[ $(stored_files files) == 7 ]] || fail "the files of the example were not kept"
	submit "$port" "/episodes/$id/delete" 303 /episodes -d ''
	id=$(field_of "$TMPDIR/episode.json" .id)
	unsaved=$(stored_files uploads)

	step "files that don't fit are refused and not stored"
	upload cover big.png image/png 10485761 | tee "$TMPDIR/refused.txt"
	grep -q '^422 .*Cover must be at most 10 MB' "$TMPDIR/refused.txt" || fail "a file over the limit got a link"
	cover=$(CONTENT_TYPE=application/pdf upload cover fake.png image/png 2000)
	submit "$port" "/episodes/$id" 422 'its content is something else' -d title=One --data-urlencode "cover.key=$cover" -d cover.name=fake.png
	[[ $(stored_files uploads) == "$unsaved" && $(stored_files files) == 4 ]] || fail "a refused file stayed"

	step "JSON replaces a file, and a 2 GB video uses little memory"
	cover=$(upload cover new.png image/png 2000)
	curl -sS -X PUT -H 'Accept: application/json' -H 'Content-Type: application/json' -d "{\"cover\": {\"key\": \"$cover\", \"name\": \"new.png\"}}" "$app/episodes/$id" >"$TMPDIR/episode.json"
	[[ $(field_of "$TMPDIR/episode.json" .cover.name) == new.png && $(stored_files files) == 4 ]] || fail "the cover was not replaced: $(cat "$TMPDIR/episode.json")"
	video=$(upload 'clips[0]' large.mp4 video/mp4 2147483648)
	curl -sS -X PUT -H 'Accept: application/json' -H 'Content-Type: application/json' -d "{\"clips\": [{\"key\": \"$video\", \"name\": \"large.mp4\"}]}" "$app/episodes/$id" >"$TMPDIR/episode.json"
	[[ $(field_of "$TMPDIR/episode.json" '.clips[0].size') == 2147483648 && $(stored_files files) == 4 ]] || fail "the large video was not saved: $(cat "$TMPDIR/episode.json")"
	curl -sS -r 2147483640- -o /dev/null -w '%{http_code} %{size_download}\n' "$app$(field_of "$TMPDIR/episode.json" '.clips[0].url')" | grep '206 8' || fail "the end of the large video can't be read"
	if [[ -r /proc/$server/status ]]; then
		peak=$(awk '/^VmHWM/ { print int($2 / 1024) }' "/proc/$server/status")
		echo "most memory used: $peak MB"
		((peak < 100)) || fail "the server used $peak MB"
	fi
	submit "$port" "/episodes/$id/delete" 303 /episodes -d ''
	[[ $(stored_files files) == 0 ]] || fail "deleting the record left its files"
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
	drop_database
	step "files passed"
}

file_bucket() {
	local port=$1 s3_port=$2 app=http://127.0.0.1:$1 server cover clip id address deadline
	local endpoint=http://127.0.0.1:$s3_port
	create_with_mongo mediabucket json
	step "fibril g storage --adapter s3"
	fibril g resource episode title:string! cover:image! 'clips:[]video'
	sed -i 's|file:"image"|file:"image,public"|' pkgs/models/episodes/types.go
	fibril g storage --adapter s3 | tee "$TMPDIR/storage.txt"
	grep -q '^  STORAGE=s3' "$TMPDIR/storage.txt" || fail "the settings of S3 are not explained"
	make verify
	go build -o "$TMPDIR/server" ./cmd/server
	refuse_to_start "$port" 'set STORAGE_BUCKET' STORAGE=s3

	step "STORAGE=s3 keeps the same files in a bucket"
	docker run -d --name "$s3_container" --tmpfs /data -p "127.0.0.1:$s3_port:7070" -e ROOT_ACCESS_KEY=fibril -e ROOT_SECRET_KEY=fibril-secret "$s3_image" --port :7070 posix /data
	deadline=$((SECONDS + patience))
	until curl -s -o /dev/null "$endpoint"; do
		((SECONDS < deadline)) || fail "the S3 server did not start: $(docker logs "$s3_container" 2>&1 | tail -n 5)"
		sleep 0.2
	done
	docker exec "$s3_container" mkdir /data/media
	export STORAGE=s3 STORAGE_BUCKET=media STORAGE_REGION=us-east-1 STORAGE_ENDPOINT=$endpoint STORAGE_ACCESS_KEY_ID=fibril STORAGE_SECRET_ACCESS_KEY=fibril-secret
	stored_keys() { docker exec -w /data/media "$s3_container" find public files uploads -type f 2>/dev/null || true; }
	fibril db:migrate
	ADDRESS=127.0.0.1:$port "$TMPDIR/server" >"$TMPDIR/server.txt" 2>&1 &
	server=$!
	wait_for "$port" /health '"ok"' "$TMPDIR/server.txt"
	cover=$(node "$repo/verify/upload.mjs" "$app" /episodes/uploads cover cover.png image/png 2000)
	clip=$(node "$repo/verify/upload.mjs" "$app" /episodes/uploads 'clips[0]' clip.mp4 video/mp4 40000000)
	node "$repo/verify/upload.mjs" "$app" /episodes/uploads cover unused.png image/png 2000
	curl -sS -H 'Accept: application/json' -H 'Content-Type: application/json' -d "{\"title\": \"One\", \"cover\": {\"key\": \"$cover\", \"name\": \"cover.png\"}, \"clips\": [{\"key\": \"$clip\", \"name\": \"clip.mp4\"}]}" "$app/episodes" | tee "$TMPDIR/episode.json"
	field_of() { node -p "JSON.parse(require('fs').readFileSync(process.argv[1], 'utf8'))$1" "$TMPDIR/episode.json"; }
	id=$(field_of .id)
	stored_keys | tee "$TMPDIR/keys.txt"
	[[ $(grep -c '^public/' "$TMPDIR/keys.txt") == 1 && $(grep -c '^files/' "$TMPDIR/keys.txt") == 1 && $(grep -c '^uploads/' "$TMPDIR/keys.txt") == 1 ]] || fail "the wrong files are in the bucket"
	address=$(field_of '.clips[0].url')
	[[ $address == "$endpoint/media/files/"* ]] || fail "the video is not read from the bucket: $address"
	curl -sS -r 39999990- -o /dev/null -w '%{http_code} %{content_type} %{size_download}\n' "$address" | grep '206 video/mp4 10' || fail "the video can't be played from the middle"
	curl -sS -L -o /dev/null -w '%{http_code} %{num_redirects} %{size_download}\n' "$app$(field_of .cover.url)" | grep '200 1 2000' || fail "the public file has no permanent link"
	fibril storage:clean 2>&1 | grep 'uploads removed: 0,' || fail "a new upload was cleaned"
	curl -sS -o /dev/null -w '%{http_code}\n' -X DELETE -H 'Accept: application/json' "$app/episodes/$id" | grep 204 || fail "the record was not deleted"
	[[ $(stored_keys) == uploads/* ]] || fail "deleting the record left its files"
	kill -TERM "$server"
	wait "$server" || fail "the server did not shut down cleanly"
	drop_database
	step "files in a bucket passed"
}

file_formats() {
	local format=$1
	create_with_mongo "media$format" "$format"
	step "a resource with files in $format only"
	file_resource
	step "files in $format passed"
}

running_scenarios() {
	local pid count=0
	for pid in "${pids[@]:-}"; do
		if kill -0 "$pid" 2>/dev/null; then count=$((count + 1)); fi
	done
	echo "$count"
}

scenario() {
	local name=$1
	shift
	while (($(running_scenarios) >= scenarios_at_once)); do sleep 0.2; done
	(
		trap 'jobs -p | xargs -r kill 2>/dev/null || true' EXIT
		"$@"
	) >"$evidence/$name.txt" 2>&1 &
	names+=("$name")
	pids+=($!)
}

find_ports $$
has_mongo=yes
start_mongo $((base_port + 7)) || has_mongo=
if [[ -z $has_mongo && -n ${CI:-} ]]; then
	echo "CI needs Docker, mongod or FIBRIL_TEST_MONGO_URI" >&2
	exit 1
fi

scenario unit go test -race -timeout 30m ./...
scenario default lifecycle default html,json $((base_port + 1))
scenario api lifecycle api json $((base_port + 2))
scenario full lifecycle full html,json,xml $((base_port + 3))
scenario violations violations
scenario ports taken_ports
scenario docs-examples docs_examples
has_npm=yes
command -v npm >/dev/null || has_npm=
if [[ -n $has_npm ]]; then
	scenario docs docs_site
elif [[ -n ${CI:-} ]]; then
	echo "CI needs npm to build the docs" >&2
	exit 1
fi
scenario reload hot_reload $((base_port + 4))
scenario mail-pages mail_pages $((base_port + 8))
if [[ -n $has_mongo ]]; then
	scenario mongo-pages mongo_pages $((base_port + 5))
	scenario mongo-api mongo_api $((base_port + 6))
	scenario mongo-html mongo_html
	scenario mail-api mail_api $((base_port + 9))
	scenario sign-in-pages sign_in_pages $((base_port + 10))
	scenario clerk-pages clerk_pages $((base_port + 11))
	scenario sign-in-api sign_in_api $((base_port + 12))
	scenario clerk-api clerk_api $((base_port + 13))
	scenario switch-pages switch_pages $((base_port + 14))
	scenario switch-api switch_api $((base_port + 15))
	scenario storage storage $((base_port + 16))
	scenario files file_pages $((base_port + 17))
	scenario files-html file_formats html
	scenario files-json file_formats json
	has_s3=yes
	if command -v docker >/dev/null && command -v node >/dev/null; then
		scenario files-s3 file_bucket $((base_port + 18)) $((base_port + 19))
	else
		has_s3=
	fi
fi

annotate() {
	local file=$evidence/$1.txt reason
	[[ -n ${GITHUB_ACTIONS:-} ]] || return 0
	reason=$(
		grep '^FAILED: ' "$file" | tail -n 1 || true
		awk '/^== / { count = 0 } /^[[:space:]]*--- FAIL|_test\.go:[0-9]+:|^panic: |^FAIL[[:space:]]|^[^[:space:]]+\.go:[0-9]+:[0-9]+: / { found[count++] = $0 } END { for (i = (count > 8 ? count - 8 : 0); i < count; i++) print found[i] }' "$file"
		echo 'The output ends with:'
		tail -n 8 "$file"
	)
	reason=$(tr -d '\r' <<<"$reason" | sed 's/%/%25/g' | awk '{ printf "%s%s", separator, $0; separator = "%0A" }')
	printf '::error title=%s failed::%s\n' "$1" "$reason"
}

report() {
	local index
	for index in "${!names[@]}"; do
		if wait "${pids[$index]}"; then
			echo "ok      ${names[$index]}"
		else
			echo "FAILED  ${names[$index]} (evidence/${names[$index]}.txt)"
			tail -n 25 "$evidence/${names[$index]}.txt"
			annotate "${names[$index]}"
		fi
	done
}

report >"$evidence/summary.txt"
if [[ -z $has_mongo ]]; then
	echo "SKIPPED mongo (needs Docker, mongod or FIBRIL_TEST_MONGO_URI)" >>"$evidence/summary.txt"
fi
if [[ -z $has_npm ]]; then
	echo "SKIPPED docs (needs npm)" >>"$evidence/summary.txt"
fi
if [[ -n $has_mongo && -z $has_s3 ]]; then
	echo "SKIPPED files-s3 (needs Docker and Node.js)" >>"$evidence/summary.txt"
fi
cat "$evidence/summary.txt"
! grep -q FAILED "$evidence/summary.txt"
