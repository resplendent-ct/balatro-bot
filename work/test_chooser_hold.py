"""Synthetic check of pause, deck previews and run-number handoff without opening a game."""
from pathlib import Path
from unittest.mock import Mock
import http.client,json,socketserver,socket,subprocess,sys
src=(Path(__file__).resolve().parents[1]/'outputs/小丑牌自选牌组（实机）.command').read_text()
time=Mock()
proc=Mock()
hold_run=('same','CHECKERED','WHITE',4)
def state(deck='CHECKERED',stake='WHITE',run=4,paused=False,phase='SHOP'):
    return dict(state=phase,seed='same',deck=deck,stake=stake,ante_num=1,bot_stats=dict(run_no=run,paused=paused))
def rpc(method,*args,**kw):
    assert method=='gamestate'
    return stream.pop(0)
exec(src[src.index('import http.server'):src.index('def run_session')])
assert not ALLOWED.intersection({'start','skip_run','menu','auto_advance','load','save','eval'})
for deck in ['RED','BLUE','YELLOW','GREEN','BLACK','MAGIC','NEBULA','GHOST','ABANDONED','CHECKERED','ZODIAC','PAINTED','ANAGLYPH','PLASMA','ERRATIC']:
    for stake in ['WHITE','RED','GREEN','BLACK','BLUE','PURPLE','ORANGE','GOLD']:
        target=state(deck,stake,5,False,'BLIND_SELECT')
        stream=[state()]*2+[state(deck,stake,4)]*2+[state(deck,stake,0)]*2+[state(deck,stake,4,True)]*2+[state(deck,stake,5,True,'BLIND_SELECT')]*2+[target]*2
        proc.poll.side_effect=lambda:None if stream else 0
        assert selected_game()==target and not stream
        stream=[state(deck,stake,5,False,'GAME_OVER')]*3+[state(deck,stake,6,False,'MENU')]*5
        assert selected_game()==None and not stream
print('PASS 120 deck / stake choices, no stale handoff, no action before start, no action after game over')
