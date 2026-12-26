-- Feed the adapter observed native button states. Nothing here accesses a save.
local base="automods/balatrobot/src/lua/"
local cash,reroll
BB_ERROR_NAMES={NOT_ALLOWED="NOT_ALLOWED"}
Event=function(v) return v end
sendDebugMessage=function() end
local tick,send,back,pressed,collected,rolled,now,button
love={timer={getTime=function()return now end}}
local function box(id,parent)
  return {config={major=parent}, get_UIE_by_ID=function(self,k) return k==id and {} or nil end}
end
local function setup()
  now=0;pressed=0;collected=0;rolled=0;back=nil
  G={STATES={SHOP=1,ROUND_EVAL=2,BLIND_SELECT=3},STATE=2,
     GAME={won=true,round=12,round_resets={},dollars=18,used_vouchers={}},
     STATE_COMPLETE=true,SETTINGS={paused=true},CONTROLLER={locked=false,locks={}},
     I={UIBOX={}},E_MANAGER={add_event=function(_,e) tick=e.func end},
     FUNCS={exit_overlay_menu=function() pressed=pressed+1;G.SETTINGS.paused=false;G.OVERLAY_MENU=nil end,
            cash_out=function() collected=collected+1 end,
            reroll_boss=function() rolled=rolled+1 end}}
  cash=dofile(base.."endpoints/cash_out.lua")
  reroll=dofile(base.."endpoints/reroll.lua")
  BB_GAMESTATE=dofile(base.."utils/gamestate.lua")
  BB_GAMESTATE.get_gamestate=function() return {state=G.STATE} end
  send=function(resp) assert(not back); back=resp end
  G.round_eval=box("dollar_blind1")
  button=box("cash_out_button",G.round_eval)
end
setup()
G.OVERLAY_MENU=box("pause")
cash.execute({},send)
for i=1,5 do BB_GAMESTATE.check_game_over() end
assert(pressed==0 and collected==0 and not back)
G.OVERLAY_MENU=box("from_game_won")
BB_GAMESTATE.check_game_over()
assert(pressed==1 and not G.OVERLAY_MENU and collected==0)
G.I.UIBOX[1]=box("cash_out_button",{})
for i=1,7 do BB_GAMESTATE.check_game_over() end
assert(collected==0)
G.I.UIBOX[2]=button
for i=1,2 do BB_GAMESTATE.check_game_over() end
assert(collected==0)
for i=1,5 do BB_GAMESTATE.check_game_over() end
assert(collected==1 and not BB_GAMESTATE.pending_cash)
G.STATE=1
G.shop_jokers={cards={{children={buy_button={definition={}}}}}}
assert(tick() and back.state==1)
setup()
cash.execute({},send)
G.GAME.round=13
G.OVERLAY_MENU=box("from_game_won")
BB_GAMESTATE.check_game_over()
assert(pressed==0 and collected==0 and not BB_GAMESTATE.pending_cash)
setup()
cash.execute({},send)
now=11
BB_GAMESTATE.check_game_over()
assert(back.name=="NOT_ALLOWED" and pressed==0 and collected==0)
setup()
G.GAME.won=false
G.SETTINGS.paused=false
cash.execute({},send)
assert(collected==1 and not BB_GAMESTATE.pending_cash)
print("PASS ordinary and endless cash out, stale reward, manual pause, timeout and changed round")
local function attempt(licensed,paid,used,lock,tag,ok)
  setup()
  G.STATE=G.STATES.BLIND_SELECT
  G.blind_select_opts={}
  G.SETTINGS.paused=false
  G.GAME.used_vouchers=licensed
  G.GAME.dollars=paid
  G.GAME.round_resets.boss_rerolled=used
  G.CONTROLLER.locked=lock
  G.from_boss_tag=tag
  reroll.execute({boss=true},send)
  if ok then
    assert(rolled==1 and not back and not tick())
    G.GAME.dollars=paid-10
    assert(tick() and back.state==3)
  else
    assert(rolled==0 and back.name=="NOT_ALLOWED")
  end
end
local v={v_directors_cut=true}
attempt({},20,false,false,false,false)
attempt(v,10,false,false,false,true)
attempt(v,9,false,false,false,false)
attempt(v,10,true,false,false,false)
attempt(v,20,false,true,false,false)
attempt(v,20,false,false,true,false)
attempt({v_retcon=true},20,true,false,false,true)
print("PASS legal paid Boss reroll and voucher gates")
