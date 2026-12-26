"""Offline launcher regression. A fake game serves the loopback endpoint."""
import http.client, http.server, json, socketserver, sys, threading
from pathlib import Path
from unittest.mock import Mock
import time as wall
root=Path(__file__).resolve().parent
base=root
src=(Path(sys.argv[1]) if len(sys.argv)>1 else root.parent/'outputs/小丑牌自选牌组（实机）.command').read_text()
def game(seed,deck,stake,token):
    return dict(state='BLIND_SELECT',seed=seed,deck=deck,stake=stake,ante_num=1,bot_stats=dict(run_no=token))
a=game('TESTDECK','CHECKERED','GOLD',1)
b=game('B','BLUE','WHITE',2)
c=game('C','YELLOW','RED',4)
again=game('B','BLUE','WHITE',3)
pause=dict(a,bot_stats=dict(run_no=1,paused=True))
manual=dict(again,round_num=2,state='SELECTING_HAND')
menu=dict(a,state='MENU')
over=dict(a,state='GAME_OVER')
sequence=[menu]*5+[dict(a,state='UNKNOWN'),pause,pause,a,a]+[over]*8+[menu]*10+[b,b]+[dict(b,state='GAME_OVER')]*5+[again,again]+[again]*6+[manual,manual]+[menu]*2+[c,c]+[dict(c,state='GAME_OVER')]*3
sequence.extend([menu]*2+[a]*4+[over]*3)
expected=[a,b,again,manual,c,a,a]
seen=[]
sent=[]
def rpc(method):
    global current
    assert method=='gamestate'
    if inside:return current
    current=sequence.pop(0)
    return current
class Game(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        q=json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        sent.append(q['method'])
        data=json.dumps(dict(result=dict(current,won=True,state=q['params']['state']))).encode()
        self.send_response(200)
        self.send_header('Content-Length',str(len(data)))
        self.end_headers()
        self.wfile.write(data)
    def log_message(self,*a): pass
server0=socketserver.TCPServer(('127.0.0.1',0),Game)
threading.Thread(target=server0.serve_forever,daemon=True).start()
inside=False
def simulate(cmd):
    global inside,current
    inside=True
    chosen=current
    assert current==expected[len(seen)],(current,expected[len(seen)])
    assert '-resume' in cmd and '-endless' in cmd and '-deck' not in cmd and '-stake' not in cmd
    assert cmd[cmd.index('-runs')+1]=='1'
    seen.append(current)
    def post(method,state='BLIND_SELECT'):
        conn=http.client.HTTPConnection('127.0.0.1',int(cmd[cmd.index('-port')+1]),timeout=2)
        conn.request('POST','/',json.dumps(dict(id=127,method=method,params=dict(state=state))))
        r=conn.getresponse()
        buf=r.read()
        conn.close()
        return r.status,json.loads(buf) if r.status==200 else None
    for method in ['menu','start','save','load','set','add','eval','unknown']:
        assert post(method)[0]==403,method
    for state in ['ROUND_EVAL','GAME_OVER']:
        code,reply=post('gamestate',state)
        assert code==200 and reply['result']['won'] and reply['result']['seed']==current['seed']
    assert post('gamestate',current['state'])[0]==200
    snap=len(sent)
    current=dict(chosen,bot_stats=dict(chosen['bot_stats'],paused=True))
    assert post('play')[1]['error']['data']['name']=='CLIENT_REFRESH'
    current=dict(chosen,bot_stats=dict(chosen['bot_stats'],run_no=57))
    assert post('play')[0]==409
    current=dict(chosen,state='MENU')
    assert post('buy')[0]==409
    current=dict(chosen,money=999)
    assert post('sell')[1]['error']['data']['name']=='CLIENT_REFRESH'
    assert len(sent)==snap
    current=chosen
    inside=False
    return {3:1,6:3}.get(len(seen),0)
proc=Mock()
proc.poll.side_effect=lambda: None if sequence else 0
port=server0.server_address[1]
bot='mock'
time=Mock()
subprocess=Mock()
subprocess.call=simulate
try:
    exec(src[src.index('import http.server'):])
    assert seen==expected and not sequence and set(sent)=={'gamestate'}
    print('PASS waiting at menu, manual pause, same-seed retry, reconnect after progress, invalid actions blocked')
finally:
    server0.shutdown()
    server0.server_close()
