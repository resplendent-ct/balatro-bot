"""Optional, visible-tag-only opening rule. No seed, draw or future shop inputs."""
from time import monotonic
MAX_RETRIES = 3
FIRST = frozenset(('tag_investment','tag_holo','tag_coupon','tag_foil'))
SECOND = frozenset(('tag_investment',))
# Only known vanilla tags at Ante 1 participate. Keep other openings.
LABELS = dict(tag_uncommon='罕见',tag_rare='稀有',tag_foil='闪箔',tag_holo='镭射',
              tag_polychrome='多彩',tag_investment='投资',tag_voucher='优惠券',
              tag_boss='Boss',tag_charm='吊饰',tag_coupon='代金券',tag_double='双倍',
              tag_juggle='杂耍',tag_d_six='D6',tag_skip='速度',tag_economy='经济')
def weak(small,big):
    return (small in LABELS and big in LABELS and small not in FIRST and big not in SECOND)

import http.client
import shutil
from pathlib import Path
import tempfile

AUTO_ID = 'BalatroBot-Auto'
DEFAULT_DECK = 'CHECKERED'
DEFAULT_STAKE = 'WHITE'
# Filter only new, automatic starts. The launcher never filters a saved game.
# Checkered White showed no consistent gain from retries in the comparison.
SCREEN_TAGS = False

def prepare_save(support):
    """Initialize the dedicated profile once. Do not copy a running game."""
    source = support / 'BalatroBot-Local'
    dest = support / AUTO_ID
    def valid(folder):
        marker = folder / 'bot-isolated.txt'
        return (not folder.is_symlink() and not marker.is_symlink()
                and marker.is_file() and marker.read_text() == str(folder))
    if dest.is_symlink() or dest.exists():
        if not valid(dest) or any((dest / x).is_symlink() for x in ('1','settings.jkr','1/profile.jkr','1/meta.jkr','1/save.jkr')):
            raise RuntimeError('全自动存档目录未通过检查。已保留原有文件。')
        return dest
    # Rename a complete temporary directory so an interrupted copy cannot
    # turn an old daily save into a new automatic game.
    scratch = Path(tempfile.mkdtemp(prefix='.BalatroBot-Auto-',dir=support))
    try:
        (scratch/'1').mkdir(mode=0o700)
        (scratch/'bot-isolated.txt').write_text(str(dest))
        if valid(source) and not (source/'1').is_symlink():
            for rel in ['settings.jkr','1/meta.jkr','1/profile.jkr']:
                f = source / rel
                if f.is_file() and not f.is_symlink():
                    shutil.copyfile(f,scratch/rel)
                    (scratch/rel).chmod(0o600)
        if dest.exists() or dest.is_symlink():
            raise RuntimeError('另一个启动器正在初始化，请保留一个窗口。')
        scratch.rename(dest)
    finally:
        if scratch.exists():
            shutil.rmtree(scratch)
    return dest

def report(message):
    print(message,flush=True)

class AutoSession:
    """Follow only invitations from the verified Auto game. Never send seeds."""
    def __init__(self, token, clock=monotonic, emit=report, screen=SCREEN_TAGS):
        self.token = token
        self.clock = clock
        self.emit = emit
        self.screen = screen
        self.last = None
        self.wait_until = 0
        self.retries = 0
        self.abandoned = 0
        self.games = 0
        self.wins = 0
        self.previous = None
        self.finished = None
        self.cleared = None
        self.warning = -1

    def observe(self, gs):
        run = (gs.get('bot_stats') or {}).get('run_no')
        if run and ((gs.get('ante_num') or 0)>8 or gs.get('state')=='ROUND_EVAL' and gs.get('won')):
            self.cleared = run

    def issue(self, rpc, ticket, verb):
        self.last = ticket
        self.wait_until = self.clock()+6
        try:
            reply = rpc('auto_advance',dict(ticket=ticket,op=verb,token=self.token),timeout=4)
        except (OSError, http.client.HTTPException, ValueError, RuntimeError):
            self.emit('游戏切换中，正在确认画面。')
            return False
        return isinstance(reply,dict) and reply.get('accepted') is True

    def transition(self, gs, rpc):
        """Called on menu and loss only, after two matching snapshots."""
        state = gs.get('state')
        if state not in ('MENU','GAME_OVER'):
            return
        data = gs.get('bot_stats') or {}
        run = data.get('run_no')
        if state == 'GAME_OVER' and run and self.finished != run:
            self.finished = run
            self.games += 1
            self.observe(gs)
            self.wins += int(run == self.cleared)
            self.emit(f'本次已打完 {self.games} 局，通关 {self.wins} 局，另重开 {self.abandoned} 次。即将开始下一局。')
        auto = data.get('auto') or {}
        verb = auto.get('op')
        ticket = auto.get('ticket')
        if verb == 'invalid_save':
            if self.warning != run:
                self.emit('自动档暂时无法读取，正在等游戏恢复。不会覆盖现有进度。')
                self.warning = run
            return
        if (not isinstance(ticket,str) or not ticket
            or verb not in (('menu',) if state=='GAME_OVER' else ('new','resume'))
            or self.last == ticket and self.clock() < self.wait_until):
            return
        if state=='MENU' and (data.get('paused') or
                verb=='new' and (auto.get('deck') not in (DEFAULT_DECK,'RED') or auto.get('stake') != DEFAULT_STAKE)):
            return
        if self.issue(rpc,ticket,verb):
            self.retries = 0
            self.previous = None
            if verb=='new':
                deck = '方格牌组' if auto['deck']==DEFAULT_DECK else '红牌组'
                self.emit(f'自动开始 {deck} · 白注。')
            elif verb=='resume':
                self.emit('继续上次的全自动牌局，保留原来的进度。')

    def defer(self, gs, rpc):
        """Return True while a verified opening is being replaced."""
        stat = gs.get('bot_stats') or {}
        rec = stat.get('opening') or {}
        run = stat.get('run_no')
        if not run or not self.screen:
            return False
        if self.previous == run:
            # A timeout may mean the restart succeeded. Re-read, never replay.
            return self.clock() < self.wait_until
        if (not rec or gs.get('state')!='BLIND_SELECT' or gs.get('ante_num')!=1
                or gs.get('round_num')!=0 or gs.get('won') or stat.get('paused')
                or stat.get('skips',0)!=0 or stat.get('boss_rerolled')
                or gs.get('deck') not in (DEFAULT_DECK,'RED') or gs.get('stake') != DEFAULT_STAKE):
            return False
        small,big = rec.get('small'),rec.get('big')
        count,ticket = rec.get('retries'),rec.get('ticket')
        if (type(count) is not int or not 0<=count<=MAX_RETRIES or
                not isinstance(ticket,str) or not ticket or not isinstance(small,str) or not isinstance(big,str)):
            return False
        caption = f'开局标签  {LABELS.get(small,"未知")} / {LABELS.get(big,"未知")}'
        self.previous = run
        self.wait_until = 0
        if not weak(small,big) or max(count,self.retries) >= MAX_RETRIES:
            self.emit(caption+'，保留这局。')
            return False
        self.retries = max(count,self.retries)+1
        self.emit(f'{caption}，尝试重开 {self.retries}/{MAX_RETRIES}。')
        if self.issue(rpc,ticket,'retry'):
            self.abandoned += 1
        return True
