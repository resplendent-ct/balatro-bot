"""Use the real launcher code with the repository's local mock, never with a user save."""
from pathlib import Path
import json,http.client,socket,time,subprocess,sys
base=Path(__file__).resolve().parent
s=(Path(sys.argv[1]) if len(sys.argv)>1 else base.parent/'outputs/小丑牌自选牌组（实机）.command').read_text()
exec(next(l for l in s.splitlines() if l.startswith('bot = ')))
if len(sys.argv)>2:bot=Path(sys.argv[2]).resolve()
with socket.socket() as sock:
    sock.bind(('127.0.0.1',0))
    port=sock.getsockname()[1]
exec(s[s.index('def rpc('):s.index('env = dict(')])
exec(s[s.index('import http.server'):s.index('def run_session')].replace("'-pause','400'","'-pause','0'"))
proc=subprocess.Popen([bot,'mock','-port',str(port)])
try:
    for _ in range(100):
        try:
            if rpc('health')['status']=='ok':break
        except OSError: time.sleep(.1)
    assert proc.poll() is None
    for d,stake in [('CHECKERED','GOLD'),('BLACK','ORANGE')]:
        gs=rpc('start',{'deck':d,'stake':stake})
        chosen=selected_game()
        assert game_key(chosen)==game_key(gs) and chosen['deck']==d and chosen['stake']==stake
        code,info=play_one(chosen)
        assert code==0
        end=rpc('gamestate')
        assert end['state']=='GAME_OVER' and game_key(end)==game_key(gs)
        print('PASS',game_key(gs),end['ante_num'],flush=True)
finally:
    proc.terminate()
    proc.wait()
