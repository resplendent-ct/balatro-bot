"""Exercise the exact launcher and the built bot against a changing local board.
A free pack opens *after* the agent reads BLIND_SELECT. A second pack arrives
after the first. Only mock servers run here. No installed game is used.
"""
from pathlib import Path
import copy,http.client,http.server,json,socket,subprocess,sys,threading,time
root=Path(__file__).resolve().parent
base=root.parent
launch=Path(sys.argv[1]) if len(sys.argv)>1 else base.parent/'outputs'/'小丑牌自选牌组（实机）.command'
src=launch.read_text()
exec(next(l for l in src.splitlines() if l.startswith('bot = ')))
exec(src[src.index('def rpc('):src.index('env = dict(')])
exec(src[src.index('import http.server'):src.index('def run_session')])
with socket.socket() as sock:
    sock.bind(('127.0.0.1',0))
    port=sock.getsockname()[1]
toy=subprocess.Popen([bot,'mock','-port',str(port)],stdout=subprocess.DEVNULL)
try:
    for _ in range(150):
        try:
            if rpc('health')['status']=='ok':break
        except OSError:time.sleep(.06)
    assert toy.poll() is None
    board=rpc('start',dict(deck='PLASMA',stake='GOLD',seed='FLOWTEST'))
    assert board['state']=='BLIND_SELECT'
finally:
    toy.terminate()
    toy.wait(timeout=5)
board.update(ante_num=3,round_num=6,money=5,bot_stats=dict(run_no=2))
board['blinds']['small']['status']='SKIPPED'
board['blinds']['big'].update(status='SELECT',tag_name='',score=9600)
board['round'].update(hands_left=4,discards_left=2)
def pack(id):
    return dict(id=id,key='j_stuntman' if id==220 else 'j_blue_joker',set='JOKER',
        label='Stuntman' if id==220 else 'Blue Joker',modifier={},state={},value={'effect':''},cost={'sell':3,'buy':0})
reads=0
moves=[]
transient=True
class FakeGame(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        global reads,transient
        q=json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        method=q['method']
        result=copy.deepcopy(board)
        if method=='health':result={'status':'ok'}
        elif method=='gamestate':
            reads+=1
            if transient:
                # Real gap between settling one pack and opening the next.
                transient=False
            else:
                result.update(state='BUFFOON_PACK',pack=dict(count=1,limit=5,cards=[pack(220+len(moves))]))
        else:
            moves.append((method,q.get('params')))
            if method!='pack' or len(moves)>=2:result.update(state='GAME_OVER')
            else:
                # Reply still shows the intervening blind. The next request
                # must re-read the state before trying to choose that blind.
                board['jokers']=dict(cards=[pack(220)],count=1,limit=5)
                result=copy.deepcopy(board)
        data=json.dumps(dict(id=q.get('id'),jsonrpc='2.0',result=result)).encode()
        self.send_response(200)
        self.send_header('Content-Length',str(len(data)))
        self.send_header('Content-Type','application/json')
        self.end_headers()
        self.wfile.write(data)
    def log_message(self,*args):pass
with http.server.HTTPServer(('127.0.0.1',0),FakeGame) as server:
    port=server.server_address[1]
    thread=threading.Thread(target=server.serve_forever,daemon=True)
    thread.start()
    try:
        code,info=play_one(copy.deepcopy(board))
    finally:
        server.shutdown();thread.join()
assert code==0 and reads>=7 and moves==[('pack',{'card':0}),('pack',{'card':0})],(code,reads,moves)
print('PASS delayed two-pack handoff, two pack picks, zero stale blind or skip operations. Reads:',reads)
