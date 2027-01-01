#!/usr/bin/env bash
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
snippets=$repo/docs/snippets
work=$(mktemp -d)
mode=${1:-check}
failed=

cleanup() {
	chmod -R u+w "$work"
	rm -rf "$work"
}
trap cleanup EXIT

compare() {
	local folder=$1 file
	while IFS= read -r file; do
		if [[ $mode == --update ]]; then
			cp "$file" "$snippets/$folder/$file"
		elif ! diff -u --label "docs/snippets/$folder/$file" --label "generated $file" "$snippets/$folder/$file" "$file"; then
			touch "$work/outdated"
		fi
	done < <(cd "$snippets/$folder" && find . -type f | sed 's|^\./||' | sort)
}

create() {
	fibril new "$1" --fibril-source "$repo" "${@:2}" >/dev/null
	cd "$1"
}

mkdir "$work/bin"
(cd "$repo" && go build -o "$work/bin/fibril" ./cmd/fibril)
export PATH=$work/bin:$PATH

demo() {
	local rule check checks=() fibrillint
	create demo
	fibril g handler orders index show >/dev/null
	compare demo
	fibrillint=$(go tool -n fibrillint)
	for rule in "$snippets"/rules/*/; do
		while (($(jobs -rp | wc -l) >= 4)); do wait -n; done
		check_rule "$(basename "$rule")" &
		checks+=($!)
	done
	for check in "${checks[@]}"; do wait "$check"; done
}

check_rule() {
	local rule=$1 example=$snippets/rules/$1 message
	mkdir -p "$work/rules/$rule"
	cp -r "$work/demo" "$work/rules/$rule/wrong"
	cp -r "$work/demo" "$work/rules/$rule/right"
	cd "$work/rules/$rule/wrong"
	cp -r "$example/wrong/." .
	if message=$("$fibrillint" "-$rule" ./... 2>&1); then
		echo "fibrillint accepts docs/snippets/rules/$rule/wrong" >&2
		return 1
	fi
	message=${message//$PWD\//}
	if [[ $mode == --update ]]; then
		echo "$message" >"$example/message.txt"
	elif ! diff -u "$example/message.txt" - <<<"$message"; then
		touch "$work/outdated"
	fi
	[[ -d $example/right ]] || return 0
	cd ../right
	cp -r "$example/right/." .
	"$fibrillint" ./...
}

shop() {
	create shop --db mongo
	fibril g resource company name:string! >/dev/null
	fibril g resource invoice title:string! total:int company:ref 'notes:text?' >/dev/null
	fibril g mailer welcome >/dev/null
	compare shop

	fibril g auth --provider password >/dev/null
	fibril g resource payment amount:int! invoice:ref >/dev/null
	compare members

	fibril g mailer receipt >/dev/null
	fibril g handler receipt send --formats json --skip-tests >/dev/null
	fibril g handler report index --formats json --skip-tests >/dev/null
	cp -r "$snippets/written/." .
	if ! make generate >"$work/generate.txt" 2>&1; then
		cat "$work/generate.txt"
		return 1
	fi
	go vet ./...
	go test ./handlers/authentication ./handlers/invoice ./handlers/receipt ./handlers/report ./views/mailers
}

media() {
	create media --db mongo
	fibril g resource episode title:string! 'cover:image?' audio:audio! 'clips:[]video' >/dev/null
	compare media
}

cd "$work"
(demo) >"$work/demo.txt" 2>&1 &
demo_check=$!
(shop) &
shop_check=$!
(media) &
media_check=$!
wait "$shop_check" || failed=yes
wait "$media_check" || failed=yes
wait "$demo_check" || failed=yes
cat "$work/demo.txt"

if [[ -n $failed ]]; then exit 1; fi
if [[ -e $work/outdated ]]; then
	echo "The docs show code that fibril no longer generates. Run verify/examples.sh --update and read the pages that include it." >&2
	exit 1
fi
echo "The examples in the docs work."
