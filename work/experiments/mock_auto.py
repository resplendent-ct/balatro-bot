"""Drive two complete launcher cycles entirely on the project's Go simulator."""
import os,tempfile,http.client,subprocess,json,time,sys,types
from pathlib import Path
e=Path(__file__).resolve().parent
work=e.parent
sys.path.insert(0,str(work))
from opening import AutoSession
bot=work/'release-v411/balatro-bot-mac-arm64'
source=work/'v411'
src=(work/'optional/实机全自动.py').read_text()
# Never execute the game start, file setup, or profile handling.
rpc_only=src[src.index('def rpc('):src.index('env = dict(')]
loop=src[src.index('import http.server'):src.index('\nif auto.screen:')]
loop=loop.replace("'-pause','400'","'-pause','0','-quiet'").replace('time.sleep(.4)','time.sleep(.01)')
with tempfile.TemporaryDirectory() as td:
    base=Path(td)
    patch=base/'filelist.json'
    patch.write_text(json.dumps({'Replace':{str(source/'mock_auto_test.go'):str(e/'mock_auto_test.go')}}))
    fixture=base/'fixture.test'
    subprocess.run(['go','test','-overlay',patch,'-c','-o',fixture,'.'],cwd=source,check=True)
    proc=subprocess.Popen([fixture,'-test.run','^TestFullSessionFixture$','-test.timeout','190s'],cwd=td,env=dict(os.environ,AUTO_FIXTURE_DIR=td))
    try:
        for k in range(300):
            if (base/'url').is_file():break
            if proc.poll()!=None:raise RuntimeError('Unable to start simulator')
            time.sleep(.03)
        url=(base/'url').read_text()
        assert url.startswith("http://127.0.0.1:")
        port=int(url.split(':')[-1])
        direct='--default' in sys.argv
        auto=AutoSession('mock') if direct else AutoSession('mock',screen=True)
        assert auto.screen== (not direct)
        expected=[52910100,52910104] if direct else [52910101,52910107]
        completed=[]
        submitted=[]
        deadline=time.monotonic()+160
        class Bounded:
            def poll(self):
                assert time.monotonic()<deadline,'driver timed out'
                if submitted.count('menu')==2:return 0
                return proc.poll()
        scope=dict(port=port,base=base,sys=sys,bot=bot,proc=Bounded(),auto=auto,time=time,json=json,subprocess=subprocess,http=http,os=os)
        exec(rpc_only,scope)
        raw=scope['rpc']
        def rpc(m,*args,**kw):
            resp=raw(m,*args,**kw)
            if m=='auto_advance':
                assert resp.get('accepted')
                submitted.append(args[0]['op'])
            else:assert m=='gamestate'
            return resp
        scope['rpc']=rpc
        exec(loop,scope)
        actual=scope['play_one']
        def play(gs):
            assert gs['deck']=='CHECKERED' and gs['stake']=='WHITE'
            assert gs['seed']==str(expected[len(completed)])
            code,last=actual(gs)
            end=raw('gamestate')
            assert code==0 and end['state']=='GAME_OVER' and end['seed']==gs['seed'],(code,end['state'])
            completed.append((gs['seed'],end['ante_num'],end['won']))
            return code,last
        scope['play_one']=play
        scope['run_session']()
        assert len(completed)==2 and auto.games==2 and auto.abandoned==(0 if direct else 4)
        assert submitted==(['new','menu','new','menu'] if direct else ['new','retry','menu','new','retry','retry','retry','menu'])
        assert sum(bool(t[2]) for t in completed)==auto.wins
        print('PASS two full automatic simulator games, distinct launches, bounded retries, settlements',completed,flush=True)
        if direct:print('PASS first opening retained for each game with zero restarts',flush=True)
    finally:
        (base/'done').touch()
        try:proc.wait(5)
        except subprocess.TimeoutExpired:proc.terminate();proc.wait(5)
