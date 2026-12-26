"""Exercise the launcher state machine entirely against local synthetic records."""
from pathlib import Path
import ast, tempfile,types,time,sys,os,subprocess,json,http.client
from opening import AutoSession,prepare_save,MAX_RETRIES
here=Path(__file__).resolve().parent
def dummy(game=5,small='tag_rare',big='tag_double',retries=0,**changes):
    stat=dict(run_no=game,skips=0,paused=False,
        opening=dict(small=small,big=big,retries=retries,ticket=f't-{game}'))
    return dict(dict(deck='CHECKERED',stake='WHITE',seed='opaque',round_num=0,ante_num=1,
        state='BLIND_SELECT',bot_stats=stat),**changes)
def menu(n,op='new'):
    info=dict(ticket='t-'+str(n),op=op,deck='CHECKERED',stake='WHITE')
    return dict(state='GAME_OVER' if op=='menu' else 'MENU',
        bot_stats=dict(run_no=n,auto=info,paused=op=='menu'))
def tested_temporary_profile():
    with tempfile.TemporaryDirectory() as d:
        temp=Path(d)
        ref=temp/'BalatroBot-Local'
        (ref/'1').mkdir(parents=True)
        (ref/'bot-isolated.txt').write_text(str(ref))
        for f in ['settings.jkr','1/meta.jkr','1/profile.jkr','1/save.jkr']:
            (ref/f).write_text('dummy')
        auto=prepare_save(temp)
        assert auto!=ref and not (auto/'1/save.jkr').exists()
        assert all((auto/f).read_text()=='dummy' for f in ['1/profile.jkr','settings.jkr','1/meta.jkr'])
        (auto/'1/save.jkr').write_text('active')
        (auto/'settings.jkr').write_text('kept')
        assert prepare_save(temp)==auto and (auto/'1/save.jkr').read_text()=='active' and (auto/'settings.jkr').read_text()=='kept'
        assert (ref/'1/save.jkr').read_text()=='dummy' and (ref/'settings.jkr').read_text()=='dummy'
        (auto/'bot-isolated.txt').write_text('wrong')
        try:prepare_save(temp)
        except RuntimeError:pass
        else:raise AssertionError('Invalid marker accepted')
    with tempfile.TemporaryDirectory() as d:
        temp=Path(d)
        (temp/'BalatroBot-Auto').symlink_to(temp)
        try:prepare_save(temp)
        except RuntimeError:pass
        else:raise AssertionError('Symbolic link accepted')
    print('PASS temporary profiles, marker, symbolic link and in-progress run protection')
def guarded():
    t=[0]
    record=[]
    def log(method,args,timeout):
        assert method=='auto_advance' and set(args)=={'ticket','op','token'}
        record.append(args)
        if len(record)==1:raise TimeoutError()
        return {'accepted':True}
    gate=AutoSession('stub',lambda:t[0],lambda *a:None,True)
    assert gate.defer(dummy(),log)
    for _ in range(10):assert gate.defer(dummy(),log)
    t[0]=7
    assert not gate.defer(dummy(),log)
    assert len(record)==1
    for n in [6,7]:assert gate.defer(dummy(n),log)
    assert not gate.defer(dummy(8),log) and len(record)==MAX_RETRIES
    for key in ('tag_investment','tag_foil','tag_coupon','tag_holo','modded_tag'):
        assert not AutoSession('s',emit=lambda s:None,screen=True).defer(dummy(1,key),log)
    assert not AutoSession('s',emit=lambda s:None).defer(dummy(1),log)
    assert not gate.defer(dummy(11,retries=3),log)
    assert not gate.defer(dummy(12,round_num=1),log)
    assert not gate.defer(dummy(13,ante_num=2),log)
    gate.transition(dict(menu(14,'menu'),won=True,ante_num=8),log)
    assert not gate.wins and gate.games==1
    gate.observe(dummy(15,state='ROUND_EVAL',ante_num=8,won=True))
    gate.transition(dict(menu(15,'menu'),won=False,ante_num=8),log)
    assert gate.wins==1 and gate.games==2
    print('PASS pending actions, bounded retry, no duplicate after timeout, actual win at cash-out')
def transitions():
    src=(here/'optional/实机全自动.py').read_text()
    script=src[src.index('import http.server'):src.index('\nif auto.screen:')]
    stream=[menu(1)]*2
    for k in range(4):stream.extend([dummy(2+k,retries=k)]*2)
    stream.extend([dict(menu(5,'menu'),ante_num=10)]*2)
    stream.extend([menu(6,'resume')]*2)
    stream.extend([dummy(7,bot_stats={'run_no':7})]*2)
    stream.extend([dict(menu(7,'menu'),ante_num=5)]*2)
    stream.extend([menu(8)]*2)
    stream.extend([dummy(9,'tag_holo')]*2)
    seen=[];moves=[]
    def fake(method,params=None,timeout=0):
        if method=='gamestate':return stream.pop(0)
        assert method=='auto_advance' and params['token']=='local'
        moves.append((params['ticket'],params['op']))
        return {'accepted':True}
    class Proc:
        def poll(self):return None if stream else 0
    gate=AutoSession('local',clock=lambda:0,emit=lambda s:None,screen=True)
    ns=dict(proc=Proc(),auto=gate,sys=sys,os=os,http=http,time=types.SimpleNamespace(sleep=lambda s:None),
            subprocess=subprocess,json=json,rpc=fake,base=here,print=lambda *a,**kw:None)
    exec(script,ns)
    assert ns['ALLOWED']==set('health gamestate select skip cash_out next_round reroll buy sell rearrange use pack discard play'.split())
    def play(gs):
        seen.append(gs['bot_stats']['run_no'])
        return 0,None
    ns['play_one']=play
    ns['run_session']()
    assert seen==[5,7,9] and not stream,(seen,moves)
    assert moves==list(zip(['t-'+str(i) for i in range(1,9)],['new','retry','retry','retry','menu','resume','menu','new'])),moves
    assert gate.games==2 and gate.wins==1 and gate.abandoned==3
    print('PASS synthetic full auto, three attempts, fourth kept, auto continuation, two settlements, next game, no exposed start/retry calls')
if __name__=='__main__':
    tested_temporary_profile()
    guarded()
    transitions()
