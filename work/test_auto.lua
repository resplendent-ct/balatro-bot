-- Fully synthetic runtime. Run with texlua, no game files or client.
local key=string.rep('a',48)
local getenv=os.getenv
os.getenv=function(name)
  if name=='BALATROBOT_AUTO_KEY' then return key end
  return getenv(name)
end
local identity='BalatroBot-Auto'
local now,save,manual=0,false,false
love={timer={getTime=function()return now end},filesystem={
  getIdentity=function()return identity end,
  getSaveDirectory=function()return '/mock/'..identity end,
  getInfo=function()return save end}}
local small,big="tag_rare","tag_double"
local function back(key)
  return {effect={center={key=key}},change_to=function(self,v) self.effect.center=v end}
end
local starts,menus,retries=0,0,0
local S={MENU=1,BLIND_SELECT=2,GAME_OVER=3,SHOP=4}
G={STATES=S,STAGES={RUN=1},STAGE=1,STATE=S.MENU,STATE_COMPLETE=true,SETTINGS={profile=1},
   MAIN_MENU_UI=true,GAME={selected_back=back('b_red')},
   P_CENTERS={b_checkered={key='b_checkered',unlocked=true},b_red={key='b_red',unlocked=true}},
   CONTROLLER={held_key_times={},held_keys={},locks={}},FUNCS={}}
function G:start_run(args)
  starts=starts+1
  self.STATE,self.STATE_COMPLETE,self.blind_select_opts=S.BLIND_SELECT,true,{}
  self.SETTINGS.paused=false
  self.GAME={selected_back=self.GAME.selected_back,stake=args.stake or 1,skips=0,round=0,blind_on_deck='Small',
      round_resets={ante=1,blind_states={Small='Select',Big='Upcoming'},blind_tags={Small=small,Big=big}}}
end
G.FUNCS.setup_run=function() G.SETTINGS.paused=true end
G.FUNCS.exit_overlay_menu=function()G.OVERLAY_MENU=nil;G.SETTINGS.paused=false end
local scheduled
G.FUNCS.start_run=function(_,args) assert(not scheduled);scheduled=args;G.SETTINGS.paused=true end
local function finish()
  assert(scheduled)
  local args=scheduled
  scheduled=nil
  G:start_run(args)
end
G.FUNCS.go_to_menu=function()
  menus=menus+1
  G.STATE,G.SETTINGS.paused,G.OVERLAY_MENU=S.MENU,false,nil
  G.GAME={selected_back=back('b_red')}
end
G.FUNCS.can_continue=function()
  if save=='valid' then G.SAVED_GAME={GAME={}};return true end
  if save=='broken' then error('fixture: broken file') end
end
function G.CONTROLLER:key_hold_update(k,dt)
  assert(k=='r' and dt==0 and self.held_key_times.r>0.7)
  assert(not G.SETTINGS.paused and G.GAME.round==0)
  self.held_key_times.r=nil
  retries=retries+1
  G.FUNCS.start_run(nil,{stake=G.GAME.stake})
end
BB_GAMESTATE={get_gamestate=function()return {bot_stats={}} end}
local handler=assert(loadfile('automods/balatrobot/src/lua/endpoints/auto_advance.lua'))()
os.getenv=getenv
local function offered()
  local r=BB_GAMESTATE.get_gamestate().bot_stats
  return r.auto or r.opening
end
local function send(msg,op,token)
  local result
  handler.execute({ticket=msg and msg.ticket,op=op or msg and msg.op,token=token or key},function(r) result=r.accepted end)
  assert(type(result)=='boolean')
  return result
end
local function enter()
  local m=offered()
  assert(m.op=='new' and m.deck=='CHECKERED' and m.stake=='WHITE')
  assert(send(m))
  finish()
end
identity='BalatroBot-Local'
assert(not offered() and not send(nil))
identity='BalatroBot-Auto'
local new=offered()
assert(not send(new,'menu') and not send(new,nil,'other'))
G.SETTINGS.paused=true
assert(not send(new) and not offered())
G.SETTINGS.paused=false
enter()
local base=offered()
assert(not send(new))
assert(G.GAME.selected_back.effect.center.key=='b_checkered')
for k=0,2 do
  local invitation=offered()
  assert(invitation.op=='retry' and invitation.retries==k)
  assert(send(invitation))
  assert(not send(invitation) and not offered())
  finish()
  assert(not send(invitation))
end
assert(retries==3 and starts==4 and offered().retries==3)
assert(not send(offered()) and not send(base))
G.STATE=S.GAME_OVER
assert(not offered())
G.SETTINGS.paused=true
G.OVERLAY_MENU={get_UIE_by_ID=function(self,id)return id=='from_game_over' end}
local menu=offered()
assert(menu.op=='menu' and send(menu) and not send(menu))
assert(menus==1 and offered().op=='new')
-- Never reroll resumes, seeded starts, challenges or a manual start.
save='broken'
assert(offered().op=='invalid_save' and not send(offered()))
save='valid'
local m=offered()
assert(m.op=='resume' and send(m))
finish()
assert(not offered())
for _,args in ipairs({{},{seed='anything'},{savetext={}},{challenge={}}})do
  G:start_run(args)
  assert(not offered())
end
save=false
G.FUNCS.go_to_menu()
G.P_CENTERS.b_checkered.unlocked=false
assert(offered().deck=='RED')
G.P_CENTERS.b_checkered.unlocked=true
for _,tags in ipairs({{'tag_investment','tag_rare'},{'tag_coupon','tag_rare'},{'tag_foil','tag_double'},
  {'tag_holo','tag_rare'},{'tag_rare','tag_investment'},{'unknown','tag_skip'}}) do
  G.FUNCS.go_to_menu()
  small,big=tags[1],tags[2]
  enter()
  assert(offered().retries==0 and not send(offered()))
end
small,big='tag_rare','tag_skip'
for _,change in ipairs({
  function()G.GAME.round=1 end,function()G.GAME.round_resets.ante=2 end,
  function()G.GAME.blind_on_deck='Big' end,function()G.GAME.skips=1 end,
  function()G.GAME.round_resets.blind_states.Small='Skipped' end,
  function()G.GAME.tags={'tag_double'} end,function()G.GAME.challenge=true end,
  function()G.GAME.seeded=true end,function()G.GAME.won=true end,function()G.GAME.stake=2 end,
  function()G.GAME.consumeable_usage_total={tarot=1}end,function()G.GAME.round_resets.boss_rerolled=true end,
  function()G.OVERLAY_MENU={}end,function()G.SETTINGS.paused=true end,function()G.STATE=S.SHOP end,
  function()G.CONTROLLER.locked=true end,function()G.CONTROLLER.held_keys.r=true end,
  function()G.CONTROLLER.held_key_times.r=0.2 end,function()G.CONTROLLER.locks.frame=true end,
  function()G.CONTROLLER.frame_buttonpress=true end,function()now=now+21 end}) do
  G.FUNCS.go_to_menu()
  G.CONTROLLER.locked,G.CONTROLLER.held_keys.r,G.CONTROLLER.held_key_times.r,G.CONTROLLER.locks.frame,G.CONTROLLER.frame_buttonpress=false,nil,nil,false,false
  enter()
  local msg=offered()
  assert(msg and msg.op=='retry')
  change()
  assert(not send(msg) and not offered())
end
G.FUNCS.go_to_menu()
enter()
local stale=offered()
G.GAME.round_resets.blind_tags.Small='tag_uncommon'
assert(not send(stale))
local orig=G.FUNCS.start_run
G.CONTROLLER.key_hold_update=function()error('fixture: controller failed')end
assert(not send(offered()) and G.FUNCS.start_run==orig and not G.CONTROLLER.held_key_times.r)
assert(not offered() and retries==3)
print('PASS synthetic menu / resume / isolation / duplicate and stale actions / 3 restarts / 21 state guards / cleanup')

local logger = dofile('automods/balatrobot/src/lua/utils/logger.lua')
local params = {token='FAKE_SECRET',ticket='FAKE_TICKET',op='retry'}
local text = logger.serialize_params(params)
assert(not text:find('FAKE_') and text:find('retry') and params.token == 'FAKE_SECRET')
print('PASS redaction of local credentials in diagnostic output')
