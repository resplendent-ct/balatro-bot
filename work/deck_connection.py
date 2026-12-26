"""Connect only to the isolated instance opened by the user's bot launchers."""
import fcntl
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import time
from opening import AUTO_ID, prepare_save

def command(*args):
    p = subprocess.run(args, text=True, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    return p.returncode, p.stdout.strip()

def pids(pattern):
    code, output = command('/usr/bin/pgrep', '-f', pattern)
    if code not in (0, 1):
        raise SystemExit('无法确认游戏是否在运行。为避免重复开局，已停止。')
    return [int(i) for i in output.split() if i.isdigit() and int(i) != os.getpid()]

def existing_session(game, base, save):
    games = pids('^'+re.escape(str(game))+'([[:space:]]|$)')
    if not games:
        return None
    if len(games) != 1:
        raise SystemExit('有多个小丑牌窗口，未接手。')
    pid = games[0]
    if pids(re.escape(str(base/'optional/实机全自动.py'))+'$') or pids(re.escape(str(base))+'/release-[^/]+/balatro-bot-mac-arm64 play '):
        raise SystemExit('另一个机器人正在打牌。请先在原终端按 Control + C 停止它。游戏可以保持打开。')
    marker = save/'bot-isolated.txt'
    if save.is_symlink() or marker.is_symlink() or not marker.is_file() or marker.read_text()!=str(save):
        raise SystemExit('当前窗口不是独立机器人存档，未接手。')
    flag, info = command('/usr/sbin/lsof','-nP','-a','-p',str(pid),'-d','1','-Fn')
    log = next((base/f for f in ('auto-game.log','choose-game.log')
                if 'n'+str(base/f) in info.splitlines() and (base/f).is_file() and not (base/f).is_symlink()),None)
    if flag or not log:
        raise SystemExit('当前小丑牌窗口不是本启动器的独立窗口，未接手。')
    with log.open('rb') as f:
        header = f.read(65536).decode('utf-8','replace')
    ports = re.findall(r'HTTP server listening on http://127\.0\.0\.1:(\d+)', header)
    if len(ports)!=1 or not any(line.endswith('Bot save: '+str(save)) for line in header.splitlines()):
        raise SystemExit('未能确认独立存档和游戏接口，未接手。')
    port = int(ports[0])
    code, listeners = command('/usr/sbin/lsof','-nP','-a','-p',str(pid),'-iTCP','-sTCP:LISTEN','-Fn')
    if code or f'n127.0.0.1:{port}' not in listeners.splitlines():
        raise SystemExit('游戏连接不属于当前窗口，未接手。')
    return pid, port

class Attached:
    def __init__(self,pid):
        self.pid = pid
    def poll(self):
        try:
            os.kill(self.pid,0)
        except OSError:
            return 0
        return None

def connect(base, game, bot, env):
    os.umask(0o077)
    lease = (base/'choose-deck.lock').open('a')
    try:
        fcntl.flock(lease,fcntl.LOCK_EX|fcntl.LOCK_NB)
    except BlockingIOError:
        raise SystemExit('自选牌组模式已在运行，直接在游戏里选牌组即可。')
    support = Path.home()/'Library/Application Support'
    save = support/AUTO_ID
    marker = save/'bot-isolated.txt'
    if not bot.is_file() or not os.access(bot,os.X_OK):
        raise SystemExit('找不到纯规则版机器人。')
    current = existing_session(game,base,save)
    hold = None
    if current:
        pid,port = current
        proc=Attached(pid)
        rule = base/'choose-deck-handoff.json'
        if rule.is_file():
            rec=json.loads(rule.read_text())
            if (rec['pid'],rec['port'],rec['marker'])==(pid,port,marker.stat().st_mtime_ns):
                hold=tuple(rec['key'])
        print('已连接独立游戏窗口。保留当前存档，不替你选牌组。',flush=True)
    else:
        for f in [game,base/'automods/isolated/lovely.toml',base/'liblovely.dylib']:
            if not f.is_file():
                raise SystemExit(f'缺少文件 {f}')
        prepare_save(support)
        with socket.socket() as s:
            s.bind(('127.0.0.1',0))
            port=s.getsockname()[1]
        env.pop('BALATROBOT_AUTO_KEY',None)
        env.update(LOVELY_MOD_DIR=str(base/'automods'),BALATROBOT_PORT=str(port))
        before=marker.stat().st_mtime_ns
        with (base/'choose-game.log').open('w') as f:
            proc=subprocess.Popen([game],env=env,stdout=f,stderr=subprocess.STDOUT,start_new_session=True)
        for _ in range(120):
            if proc.poll() is not None:
                raise SystemExit('游戏已退出，未接手。')
            if marker.is_file() and marker.stat().st_mtime_ns!=before and marker.read_text()==str(save):
                break
            time.sleep(.4)
        else:
            raise SystemExit('独立存档未确认，未接手。')
    return proc, port, lease, hold
