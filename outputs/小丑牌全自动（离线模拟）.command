#!/bin/zsh
set -eu
runner="${0:A:h:h}/work/release-offline-fixed/rules-runner"
if [[ ! -x "$runner" ]]; then
  print -u2 '找不到独立模拟器，请将启动器放回项目的 outputs 文件夹。'
  exit 1
fi
exec "$runner" -runs 0 -interval 700ms -tags=false "$@"
