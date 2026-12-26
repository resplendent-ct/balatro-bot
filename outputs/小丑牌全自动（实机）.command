#!/bin/zsh
set -euo pipefail
umask 077
root="${0:A:h:h}/work"
cd "$root"
log="$root/auto-session-$(/bin/date +%Y%m%d-%H%M%S)-$$.log"
print '《小丑牌》实机全自动 · 只使用独立的全自动存档。'
print '保持游戏窗口和本窗口开启。按 Control + C 停止接手，退出游戏也会停止。'
python3 -u "$root/optional/实机全自动.py" 2>&1 | /usr/bin/tee "$log"
