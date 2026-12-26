#!/usr/bin/env python3
import os, sys, subprocess, socket, time, json, http.client
from pathlib import Path

home = Path.home()
base = Path(__file__).resolve().parent.parent
sys.path.insert(0,str(base))
from opening import AutoSession, prepare_save
import secrets
auto_key = secrets.token_hex(24)
auto = AutoSession(auto_key)
game = home / 'Library/Application Support/Steam/steamapps/common/Balatro/Balatro.app/Contents/MacOS/love'
bot = base / 'release-v411/balatro-bot-mac-arm64'

if subprocess.run(['pgrep','-f',str(game)],stdout=subprocess.DEVNULL).returncode == 0:
    sys.exit('《小丑牌》已在运行。请先退出游戏，以免同时操作两个窗口。')
for f in [game, bot, base/'automods/isolated/lovely.toml', base/'liblovely.dylib']:
    if not f.is_file():
        sys.exit(f'缺少文件 {f}')
os.chdir(base)
save = prepare_save(home/'Library/Application Support')
marker = save / 'bot-isolated.txt'
with socket.socket() as s:
    s.bind(('127.0.0.1', 0))
    port = s.getsockname()[1]
def rpc(method, params=None, timeout=2):
    c = http.client.HTTPConnection('127.0.0.1', port, timeout=timeout)
    try:
        c.request('POST','/',json.dumps(dict(jsonrpc='2.0',method=method,params=params or {},id=1)),{'Content-Type':'application/json'})
        obj = json.loads(c.getresponse().read())
        if 'error' in obj:
            raise RuntimeError(obj['error'])
        return obj['result']
    finally:
        c.close()
env = dict(os.environ, BALATROBOT_AUTO_KEY=auto_key, DYLD_INSERT_LIBRARIES=str(base/'liblovely.dylib'), LOVELY_MOD_DIR=str(base/'automods'), BALATROBOT_FAST='1', BALATROBOT_HEADLESS='0', BALATROBOT_DEBUG='0', BALATROBOT_HOST='127.0.0.1', BALATROBOT_PORT=str(port))
before = marker.stat().st_mtime_ns if marker.exists() else None
print(f'实机全自动 · 纯规则 V4.1.1 启动《小丑牌》，本机端口 {port}。请保持窗口打开。',flush=True)
with open('auto-game.log','w') as log:
    proc = subprocess.Popen([game], env=env, stdout=log, stderr=subprocess.STDOUT, start_new_session=True)
for i in range(120):
    if proc.poll() is not None:
        sys.exit('游戏已退出，请检查 work/auto-game.log。')
    time.sleep(.4)
    if not (marker.is_file() and marker.stat().st_mtime_ns != before and marker.read_text()==str(save)):
        continue
    try:
        if rpc('health').get('status')=='ok':
            break
    except (OSError, http.client.HTTPException, ValueError, RuntimeError):
        pass
else:
    sys.exit('未能确认独立存档和游戏连接，未启动机器人。')
import http.server, socketserver, threading

ACTIVE = {'BLIND_SELECT','SELECTING_HAND','SHOP','ROUND_EVAL','SMODS_BOOSTER_OPENED',
          'TAROT_PACK','PLANET_PACK','SPECTRAL_PACK','STANDARD_PACK','BUFFOON_PACK'}
ALLOWED = {'health','gamestate','select','skip','cash_out','next_round','reroll','buy',
           'sell','rearrange','use','pack','discard','play'}
READS = {'health','gamestate'}
UNAVAILABLE = (OSError, http.client.HTTPException, RuntimeError, ValueError)

def stats(gs):
    details = gs.get('bot_stats')
    return details if isinstance(details,dict) else {}

def game_key(gs):
    # A manual restart may keep the same seed. The token is local to this game process.
    return tuple(gs.get(k) for k in ('seed','deck','stake')) + (stats(gs).get('run_no',0),)

def paused(gs):
    d = stats(gs)
    return d.get('paused',False) and not (gs.get('state')=='ROUND_EVAL' and gs.get('won') and d.get('win_screen'))

def card_ids(gs, area):
    group = gs.get(area)
    if not isinstance(group,dict):
        return ()
    return tuple((c.get('id'), c.get('key')) for c in group.get('cards',[]) if isinstance(c,dict))

def position(gs):
    # Ignore animation text, card hover and cursor changes.
    r = gs.get('round')
    r = r if isinstance(r,dict) else {}
    blind = gs.get('blinds')
    blind = blind if isinstance(blind,dict) else {}
    return (gs.get('state'),gs.get('ante_num'),gs.get('round_num'),gs.get('money'),
            tuple(r.get(k) for k in ('hands_left','discards_left','hands_played','discards_used','chips')),
            tuple((k, b.get('status')) for k,b in sorted(blind.items()) if isinstance(b,dict)),
            tuple(card_ids(gs,k) for k in ('hand','jokers','consumables','shop','pack','packs','vouchers')))

def selected_game(blocked=None):
    previous = None
    print('正在检查全自动存档。按 Control + C 停止自动操作。',flush=True)
    while proc.poll() is None:
        time.sleep(.4)
        try:
            gs = rpc('gamestate')
        except UNAVAILABLE:
            previous = None
            continue
        auto.observe(gs)
        state = gs.get('state')
        if state in ('MENU','GAME_OVER'):
            blocked = None
            info = stats(gs).get('auto') or {}
            stamp = (state,stats(gs).get('run_no'),info.get('ticket'))
            if stamp == previous:
                auto.transition(gs,rpc)
                previous = None
            else:
                previous = stamp
            continue
        key = game_key(gs)
        here = (key,position(gs))
        if (state not in ACTIVE or not all(key[:3]) or gs.get('ante_num',0) <= 0
                or paused(gs) or blocked == here):
            previous = None
            continue
        if previous == here:
            if auto.defer(gs,rpc):
                previous = None
                continue
            return gs
        previous = here
    return None

class LocalBot(http.server.BaseHTTPRequestHandler):
    def log_message(self,*args):
        pass

    def answer(self, obj):
        body = json.dumps(obj).encode()
        self.send_response(200)
        self.send_header('Content-Type','application/json')
        self.send_header('Content-Length',str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        try:
            size = int(self.headers.get('Content-Length','0'))
            if size < 1 or size > 65536 or self.path != '/':
                self.send_error(400)
                return
            data = self.rfile.read(size)
            req = json.loads(data)
            if not isinstance(req,dict) or req.get('method') not in ALLOWED:
                self.send_error(403)
                return
            method = req['method']
            if method not in READS:
                # Recheck the game immediately before an action, including after a user pause.
                try:
                    now = rpc('gamestate')
                except UNAVAILABLE:
                    now = None
                if now is not None and (game_key(now) != self.server.selected_key or now.get('state')=='MENU'):
                    self.send_error(409)
                    return
                if (not now or paused(now) or now.get('state') not in ACTIVE
                        or position(now) != self.server.last_position):
                    self.answer(dict(jsonrpc='2.0',id=req.get('id'),error=dict(
                        code=-32002,message='Read current state first',data=dict(name='CLIENT_REFRESH'))))
                    return
            conn = http.client.HTTPConnection('127.0.0.1', port, timeout=4 if method in READS else 14)
            try:
                conn.request('POST','/',data,{'Content-Type':'application/json'})
                reply = json.loads(conn.getresponse().read())
            finally:
                conn.close()
            gs = reply.get('result')
            if isinstance(gs,dict) and 'state' in gs:
                if gs.get('state')!='GAME_OVER' and (game_key(gs)!=self.server.selected_key or gs.get('state')=='MENU'):
                    self.send_error(409)
                    return
                auto.observe(gs)
                self.server.last_position = position(gs)
            self.answer(reply)
        except (BrokenPipeError,ConnectionResetError):
            return
        except UNAVAILABLE:
            try:
                self.send_error(502)
            except OSError:
                pass

def play_one(selected):
    print(f"纯规则版正在接手 {selected['deck']} · {selected['stake']} · {selected['seed']}，通关后继续无尽。",flush=True)
    with socketserver.TCPServer(('127.0.0.1',0),LocalBot) as server:
        server.selected_key = game_key(selected)
        server.last_position = position(selected)
        thread = threading.Thread(target=server.serve_forever,args=(0.1,),daemon=True)
        thread.start()
        try:
            cmd = [bot,'play','-port',str(server.server_address[1]),'-resume','-endless','-runs','1',
                   '-think','2','-pause','400','-scorelog',str(base/'auto-score-differences.jsonl')]
            code = subprocess.call(cmd)
        finally:
            server.shutdown()
            thread.join()
        return code,(server.selected_key,server.last_position)

def run_session():
    blocked = None
    while proc.poll() is None:
        selected = selected_game(blocked)
        if selected is None:
            break
        code,last = play_one(selected)
        if proc.poll() is not None:
            break
        if code == 0:
            blocked = None
            print('本局结束，正在核对结算界面。',flush=True)
        elif code == 3:
            # Only a read failed. Never use this path for an uncertain move.
            blocked = None
            print('正在等游戏恢复响应，连上后会重新核对牌局并继续。',flush=True)
            time.sleep(.8)
        else:
            # Never retry a failed action against the same unchanged screen.
            blocked = last
            print('操作结果未确认，等画面更新后会自动继续。',flush=True)
    print('游戏已退出，自动接手已停止。',flush=True)

if auto.screen:
    print('只按两个公开标签筛选新局，最多重开 3 次。重开会打断全自动档的连胜。',flush=True)
try:
    run_session()
except KeyboardInterrupt:
    print('已停止自动接手。',flush=True)
