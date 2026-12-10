#!/bin/sh
# Устанавливает Typst CLI закреплённой версии (PDF, решение 62) в каталог $1, по умолчанию
# /usr/local/bin. Единственное место, где заданы версия и контрольная сумма: скрипт вызывают
# Dockerfile, CI и разработчик (task typst-install). Шаблоны написаны под 0.15.x — API не
# стартует с другой минорной версией (internal/pdf).
set -eu

TYPST_VERSION=0.15.1
TYPST_SHA256=a6d077d0a95eed5a2eba715b2dae06be954f624ccbf85758a03f389ded33118c
TARGET=typst-x86_64-unknown-linux-musl # статическая сборка: работает и в distroless

dest=${1:-/usr/local/bin}
if [ "$(uname -m)" != x86_64 ]; then
	echo "install-typst: поддерживается только x86_64, у вас $(uname -m)" >&2
	exit 1
fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL -o "$tmp/typst.tar.xz" "https://github.com/typst/typst/releases/download/v$TYPST_VERSION/$TARGET.tar.xz"
echo "$TYPST_SHA256  $tmp/typst.tar.xz" | sha256sum -c -
tar -xJf "$tmp/typst.tar.xz" -C "$tmp"
mkdir -p "$dest"
install -m 755 "$tmp/$TARGET/typst" "$dest/typst"
"$dest/typst" --version
